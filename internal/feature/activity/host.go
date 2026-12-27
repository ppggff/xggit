package activity

import (
	"encoding/json"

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
