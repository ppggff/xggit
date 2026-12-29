package activity

import (
	"encoding/json"
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/pagekind"

	"xggit/internal/cmdexec"
	"xggit/internal/feature"
)

// Host is what the panel needs from the application.
type Host interface {
	feature.Host
	Activity() *Engine
	Tasks() []Task     // that are running
	Recents() []Recent // of the repository in front, latest first
	Updating() (offered, busy bool)
	Animated() bool // the user has not turned the motion off
	// Front names the repository in front. It changes with every one.
	Front() string
	// Raise closes what would cover the panel.
	Raise(*cmdexec.Execution) error
}

// Task is work of the application. One with a title of its own keeps it; the
// panel leaves out others that it has no name for.
type Task struct {
	Identity, Name, Owner, Context string
	Generation                     uint64
	Cancel                         *Request
	Title, Icon, Action            string
}

// Request is a command that the panel offers with a task.
type Request struct {
	Version   int             `json:"version"`
	ID        string          `json:"id"`
	Arguments json.RawMessage `json:"arguments,omitempty"`
	Source    string          `json:"source,omitempty"`
}

// Recent is a place that the user has been to, and the command that returns.
type Recent struct {
	Icon      string              `json:"icon"`
	PageKind  string              `json:"pageKind,omitempty"`
	Summary   string              `json:"summary,omitempty"`
	ID        string              `json:"id"`
	Kind      string              `json:"kind"`
	Title     string              `json:"title"`
	Detail    string              `json:"detail,omitempty"`
	Command   string              `json:"commandId"`
	Arguments feature.Destination `json:"arguments"`
	Disabled  string              `json:"disabledReason,omitempty"`
}

// RecentLimit counts places that have a command, not skipped candidates.
const RecentLimit = 8

// FileTask holds the installed path and, if there is one, the path of
// the original request. Never inspect a file request for other task kinds.
type FileTask struct{ Current, Requested, Status string }

func (v Task) OnPage(id, title string, file func() FileTask) Task {
	path := ""
	if v.Name == "file" {
		f := file()
		path = f.Current
		if f.Status == "accepted" {
			path = f.Requested
		}
	}
	if path != "" && !strings.Contains(title, path) {
		title += " · " + path
	}
	v.Owner, v.Context = id, strings.TrimPrefix(v.Context+" · "+title, " · ")
	return v
}

func Enrichment(page string, generation uint64, mode, repo, title, failure, label, action string, cancel *Request) Task {
	return Task{Identity: cmdkernel.Key([]any{page, generation, mode}), Icon: "refresh", Name: "history-enrich", Owner: page, Title: label, Context: repo + " · " + title + " " + failure, Generation: generation, Cancel: cancel, Action: action}
}

// ShowEnrichment checks the cheapest condition first. Checking a history
// filter can inspect a draft and must be skipped for stale or unnamed work.
func ShowEnrichment(label string, current, reading func() bool) bool {
	return label != "" && current() && !reading()
}

// PageTitle describes working comparisons by their translated scope.
// All other page kinds retain their own title.
func PageTitle(kind pagekind.Kind, title string, scope func() string) string {
	if kind == pagekind.Working {
		return scope()
	}
	return title
}
