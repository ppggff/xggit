package app

// Cross-feature coordination. Connect the workspace, export, update and job owners to the
// notification history.

import (
	"fmt"
	"time"
	"xggit/internal/feature"
	"xggit/internal/feature/panels"
)

const noticeHistoryLimit = panels.Limit
const noticeDuration = panels.Duration
const updateNoticeKind = panels.Update

type UINotificationState = panels.Summary
type notificationRecord = panels.Record

func (a *App) notificationUIState() UINotificationState {
	return a.notices.Summary(a.commandRun(), time.Now())
}
func (a *App) noticeHistoryToken() string { return a.notices.Token(a.commandRun()) }
func (a *App) observeShellNotices(now time.Time) {
	a.notices = a.notices.Observe(a.error, a.openJob.Err, a.exports.Slot().Err, a.exports.State.Path(), now, newCommandRequestID)
}
func (a *App) setWorkspaceError(message string) { a.notices = a.notices.WithWorkspaceError(message) }
func (a *App) feedback(kind, message string) {
	a.notices = a.notices.Feedback(kind, message, time.Now(), newCommandRequestID)
}
func (a *App) exported(path string) {
	a.notices = a.notices.WithExport(path, time.Now(), newCommandRequestID)
}
func (a *App) dismissNotice(id string) { a.notices = a.notices.Dismiss(id) }
func (a *App) readNotice(id string)    { a.notices = a.notices.Read(id) }

func (h panelsHost) Notices() panels.State { return h.a.notices }
func (h panelsHost) Mark(plan panels.HistoryChange) (feature.Intent[panels.Host], error) {
	a := h.a
	v := &auxiliaryIntent{}
	v.before, v.after, v.kind, v.changed = plan.Effect()
	v.validate = func() error { return plan.Check(a.notices, a.commandRun()) }
	v.swap = func() { a.notices = plan.Apply(a.notices) }
	return coordinateAuxiliary[panels.Host](a, v), nil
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
