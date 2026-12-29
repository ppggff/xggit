package panels

import (
	"fmt"
	"maps"
	"slices"
	"time"
)

const Limit = 50
const Duration = 4 * time.Second
const Update = "update"

type Summary struct {
	HasCurrentError bool   `json:"hasCurrentError"`
	HasUnreadError  bool   `json:"hasUnreadError"`
	Count           int    `json:"count"`
	Unread          int    `json:"unread"`
	ActiveID        string `json:"activeId,omitempty"`
	HistoryToken    string `json:"historyToken"`
}

type Record struct {
	ID, Kind, Message string
	At                time.Time
	Unread            bool `json:",omitempty"`
}

type failure struct {
	record    Record
	dismissed bool
}

// Notices own presentation history. A dismissal changes neither the underlying
// failure nor the source job. The only durable values are historical records.
type State struct {
	history        []Record
	failures       map[string]failure
	feedback       Record
	workspaceError string
	exportPath     string
	revision       uint64
}

func (r Record) IsError() bool                          { return r.Kind != "copied" && r.Kind != "exported" && r.Kind != Update }
func (n State) WorkspaceError() string                  { return n.workspaceError }
func (n State) WithWorkspaceError(message string) State { n.workspaceError = message; return n }
func (n State) Revision() uint64                        { return n.revision }
func (n State) Token(run string) string                 { return fmt.Sprintf("%s:%d", run, n.revision) }
func (n State) Count() int                              { return len(n.history) }
func (n State) At(i int) Record                         { return n.history[i] }
func (n State) Save() []Record                          { return slices.Clone(n.history) }
func (n State) Restore(history []Record) State {
	n.history = slices.Clone(history[max(0, len(history)-Limit):])
	n.revision++
	return n
}
func (n State) Summary(run string, now time.Time) Summary {
	unread, errors := n.Unread()
	return Summary{HasCurrentError: n.hasCurrentError(), HasUnreadError: errors, Count: len(n.history), Unread: unread, ActiveID: n.Active(now).ID, HistoryToken: n.Token(run)}
}
func (n State) WithRecord(r Record) (State, Record) {
	if r.Kind == "copied" {
		return n, r
	}
	r.Unread = true
	next := make([]Record, min(len(n.history)+1, Limit))
	copy(next, n.history[max(0, len(n.history)+1-Limit):])
	next[len(next)-1] = r
	n.history = next
	n.revision++
	return n, r
}
func (n State) WithFeedback(r Record) State { n.feedback = r; return n }
func (n State) Feedback(kind, message string, now time.Time, id func() string) State {
	next, r := n.WithRecord(Record{ID: id(), Kind: kind, Message: message, At: now})
	return next.WithFeedback(r)
}
func (n State) WithExport(path string, now time.Time, id func() string) State {
	n.exportPath = path
	if path != "" {
		return n.Feedback("exported", path, now, id)
	}
	if n.feedback.Kind == "exported" {
		n.feedback = Record{}
	}
	return n
}
func (n State) Unread() (count int, hasError bool) {
	for _, entry := range n.history {
		if entry.Unread {
			count++
			hasError = hasError || entry.IsError()
		}
	}
	return
}

// Dismissing a toast is not resolution. Only the owning error source clears this flag.
func (n State) hasCurrentError() bool {
	for _, failure := range n.failures {
		if failure.record.Message != "" {
			return true
		}
	}
	return false
}

func (n State) Active(now time.Time) Record {
	for _, source := range []string{"workspace", "application", "open", "export"} {
		if failure := n.failures[source]; failure.record.ID != "" && !failure.dismissed {
			return failure.record
		}
	}
	if n.feedback.ID != "" && now.Before(n.feedback.At.Add(Duration)) {
		return n.feedback
	}
	return Record{}
}

func (n State) Read(id string) State {
	for i, entry := range n.history {
		if entry.Unread && (id == "" || entry.ID == id) {
			n.history = slices.Clone(n.history)
			for idx := i; idx < len(n.history); idx++ {
				if id == "" || n.history[idx].ID == id {
					n.history[idx].Unread = false
				}
			}
			n.revision++
			break
		}
	}
	return n
}
func (n State) ClearRead() State {
	next := make([]Record, 0, len(n.history))
	for _, entry := range n.history {
		if entry.Unread {
			next = append(next, entry)
		} else {
			n = n.hide(entry.ID)
		}
	}
	n.history = next
	n.revision++
	return n
}
func (n State) Dismiss(id string) State { return n.Read(id).hide(id) }
func (n State) hide(id string) State {
	if n.feedback.ID == id {
		n.feedback = Record{}
		return n
	}
	for key, v := range n.failures {
		if v.record.ID == id {
			n.failures = maps.Clone(n.failures)
			v.dismissed = true
			n.failures[key] = v
			break
		}
	}
	return n
}

// Observe adds a record once when an error changes. Retain dismissed
// errors until their source recovers, without reviving the toast on a redraw.
func (n State) Observe(application, open, export, path string, now time.Time, id func() string) State {
	copied := false
	for _, s := range [...]struct{ source, message string }{
		{"application", application}, {"workspace", n.workspaceError}, {"open", open}, {"export", export},
	} {
		if n.failures[s.source].record.Message == s.message {
			continue
		}
		if !copied {
			n.failures = maps.Clone(n.failures)
			if n.failures == nil {
				n.failures = make(map[string]failure)
			}
			copied = true
		}
		if s.message == "" {
			delete(n.failures, s.source)
			continue
		}
		var r Record
		n, r = n.WithRecord(Record{ID: id(), Kind: s.source, Message: s.message, At: now})
		n.failures[s.source] = failure{record: r}
	}
	if n.exportPath != path {
		n = n.WithExport(path, now, id)
	}
	return n
}

// ApplicationError reads a recovery warning ahead of a transient command
// error, without adding either to the notification history.
func (n State) ApplicationError(message string) string {
	if n.workspaceError != "" {
		return n.workspaceError
	}
	return message
}
