package app

import (
	"fmt"
	"slices"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
)

const noticeHistoryLimit = 50
const noticeDuration = 4 * time.Second
const updateNoticeKind = "update"

type UINotificationState struct {
	HasCurrentError bool   `json:"hasCurrentError"`
	HasUnreadError  bool   `json:"hasUnreadError"`
	Count           int    `json:"count"`
	Unread          int    `json:"unread"`
	ActiveID        string `json:"activeId,omitempty"`
	HistoryToken    string `json:"historyToken"`
}

func (a *App) notificationUIState() UINotificationState {
	n := &a.notices
	unread, errorUnread := n.unread()
	return UINotificationState{HasCurrentError: n.hasCurrentError(), HasUnreadError: errorUnread, Count: len(n.history), Unread: unread, ActiveID: n.active(time.Now()).ID, HistoryToken: a.noticeHistoryToken()}
}

type notificationRecord struct {
	ID, Kind, Message string
	At                time.Time
	Unread            bool `json:",omitempty"`
}

type notificationFailure struct {
	record    notificationRecord
	dismissed bool
}

// Notices own presentation history. A dismissal changes neither the underlying
// failure nor the source job. The only durable values are historical records.
type notificationRuntime struct {
	history        []notificationRecord
	failures       map[string]notificationFailure
	feedback       notificationRecord
	workspaceError string
	exportPath     string
	revision       uint64
}

func (n *notificationRuntime) record(kind, message string, now time.Time) notificationRecord {
	record := notificationRecord{ID: newCommandRequestID(), Kind: kind, Message: message, At: now}
	if kind == "copied" {
		return record
	}
	record.Unread = true
	if len(n.history) == noticeHistoryLimit {
		n.history = slices.Clone(n.history[1:])
	}
	n.history = append(n.history, record)
	n.revision++
	return record
}

func (n *notificationRuntime) installHistory(history []notificationRecord) {
	n.history = slices.Clone(history[max(0, len(history)-noticeHistoryLimit):])
	n.revision++
}

func (n *notificationRuntime) unread() (count int, hasError bool) {
	for _, entry := range n.history {
		if entry.Unread {
			count++
			hasError = hasError || entry.isError()
		}
	}
	return
}

func (n *notificationRuntime) read(id string) {
	for i, entry := range n.history {
		if entry.Unread && (id == "" || entry.ID == id) {
			n.history = slices.Clone(n.history)
			for idx := i; idx < len(n.history); idx++ {
				if id == "" || n.history[idx].ID == id {
					n.history[idx].Unread = false
				}
			}
			n.revision++
			return
		}
	}
}

func (n *notificationRuntime) clearRead() {
	next := make([]notificationRecord, 0, len(n.history))
	for _, entry := range n.history {
		if entry.Unread {
			next = append(next, entry)
		} else {
			n.hide(entry.ID)
		}
	}
	n.history = next
	n.revision++
}

func (a *App) noticeHistoryToken() string {
	return fmt.Sprintf("%s:%d", a.commandRun(), a.notices.revision)
}

func (a *App) resolveNoticeHistory(args cmdexec.Args) (*auxiliaryIntent, error) {
	token := a.noticeHistoryToken()
	if args.ProjectionToken != token {
		return nil, fmt.Errorf("通知记录已变化")
	}
	before := feature.PanelSummary{Panel: "notification", Key: token, Count: len(a.notices.history)}
	after := before
	unread, _ := a.notices.unread()
	v := &auxiliaryIntent{}
	switch args.Mode {
	case "read":
		v.kind, v.changed = "panel.notification.read", unread > 0
		v.swap = func() { a.notices.read("") }
	case "clear-read":
		v.kind, v.changed = "panel.notification.cleared", before.Count > unread
		after.Count = unread
		v.swap = a.notices.clearRead
	default:
		return nil, fmt.Errorf("无效通知操作")
	}
	if v.changed {
		after.Key = fmt.Sprintf("%s:%d", a.commandRun(), a.notices.revision+1)
	}
	feature.PanelFact.Set(&v.before, &before)
	feature.PanelFact.Set(&v.after, &after)
	v.validate = func() error {
		if a.noticeHistoryToken() != token {
			return fmt.Errorf("通知记录已变化")
		}
		return nil
	}
	return v, nil
}

func (a *App) observeShellNotices(now time.Time) {
	n := &a.notices
	for _, status := range []struct{ source, message string }{
		{"application", a.error},
		{"workspace", n.workspaceError},
		{"open", a.openJob.Err},
		{"export", a.exports.Slot().Err},
	} {
		if status.message == "" {
			delete(n.failures, status.source)
		} else if n.failures[status.source].record.Message != status.message {
			if n.failures == nil {
				n.failures = make(map[string]notificationFailure)
			}
			n.failures[status.source] = notificationFailure{record: n.record(status.source, status.message, now)}
		}
	}
	if n.exportPath != a.exports.State.Path() {
		n.observeExport(a.exports.State.Path(), now)
	}
}

func (n *notificationRuntime) observeExport(path string, now time.Time) {
	n.exportPath = path
	if path != "" {
		n.feedback = n.record("exported", path, now)
	} else if n.feedback.Kind == "exported" {
		n.feedback = notificationRecord{}
	}
}

// Dismissing a toast is not resolution. Only the owning error source clears this flag.
func (n *notificationRuntime) hasCurrentError() bool {
	for _, failure := range n.failures {
		if failure.record.Message != "" {
			return true
		}
	}
	return false
}

func (n *notificationRuntime) active(now time.Time) notificationRecord {
	for _, source := range []string{"workspace", "application", "open", "export"} {
		if failure := n.failures[source]; failure.record.ID != "" && !failure.dismissed {
			return failure.record
		}
	}
	if n.feedback.ID != "" && now.Before(n.feedback.At.Add(noticeDuration)) {
		return n.feedback
	}
	return notificationRecord{}
}

func (n *notificationRuntime) dismiss(id string) {
	n.read(id)
	n.hide(id)
}

func (n *notificationRuntime) hide(id string) {
	if n.feedback.ID == id {
		n.feedback = notificationRecord{}
		return
	}
	for source, failure := range n.failures {
		if failure.record.ID == id {
			failure.dismissed = true
			n.failures[source] = failure
			return
		}
	}
}

func noticeMessage(record notificationRecord, locale string) string {
	switch record.Kind {
	case "copied":
		return localize(locale, "已复制")
	case "exported":
		return fmt.Sprintf(localize(locale, "已导出：%s"), record.Message)
	case updateNoticeKind:
		return fmt.Sprintf(localize(locale, "xggit %s 可用"), record.Message)
	default:
		return record.Message
	}
}

func (r notificationRecord) isError() bool {
	return r.Kind != "copied" && r.Kind != "exported" && r.Kind != updateNoticeKind
}

func (a *App) applicationError() string {
	if a.notices.workspaceError != "" {
		return a.notices.workspaceError
	}
	return a.error
}
