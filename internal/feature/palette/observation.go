package palette

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// Builtins contribute only these four fields, in registry order, to the
// state fingerprint. User definitions retain their full dynamic schema.
type CommandList struct {
	Builtins [][4]string // ID, localized title, kind, disabled reason
	Users    []feature.CommandSpec
}

func (o CommandList) Count() int { return len(o.Builtins) + len(o.Users) }

// A different command becoming available must not discard this choice.
func (o CommandList) Find(id string) (title, disabled string, ok bool) {
	for i := range o.Count() {
		k, title, disabled := o.Choice(i)
		if k == id {
			return title, disabled, true
		}
	}
	return "", "", false
}

// The panel and navigator need labels and live availability, without a copy
// of every command's parameter tree and result contracts.
func (o CommandList) Choice(i int) (id, title, disabled string) {
	if i < len(o.Builtins) {
		row := o.Builtins[i]
		return row[0], row[1], row[3]
	}
	user := &o.Users[i-len(o.Builtins)]
	return user.ID, user.Title, user.Disabled
}

// Build a compact command list without cloning all built-in argument trees.
// Dynamic commands retain their full definitions and come last.
func ObserveCommands(n int, command func(int) (id, title, disabled string, query bool), users func() []feature.CommandSpec) CommandList {
	builtins := make([][4]string, n)
	for i := range n {
		id, title, disabled, query := command(i)
		kind := "action"
		if query {
			kind = "query"
		}
		builtins[i] = [4]string{id, title, kind, disabled}
	}
	return CommandList{Builtins: builtins, Users: users()}
}

type OutputSummary struct {
	ProjectionToken string `json:"projectionToken,omitempty"`
	Bytes           int    `json:"bytes"`
	PreviewLimit    int    `json:"previewLimit"`
	Limited         bool   `json:"limited"`
	Expanded        bool   `json:"expanded"`
}

type PanelObservation struct {
	Form   FormSummary
	Output OutputSummary
	Open   bool
	ID     string
	Values map[string]string
}

// Values already returns a separate map. There is no need for an additional
// clone between the form and its public draft.
func ObservePanel(s State, run, token string) PanelObservation {
	return PanelObservation{
		Form: s.Summary(run), Open: s.Open(), ID: s.ID(), Values: s.Values(),
		Output: OutputSummary{ProjectionToken: token, Bytes: len(s.JSON()), PreviewLimit: PreviewBytes, Limited: s.Limited(), Expanded: s.Expanded()},
	}
}

// ExecutionContext fingerprints the caller's explicit targets while keeping
// the compact built-in list and user definitions from that exact observation.
func ExecutionContext(observed any, builtins [][4]string, users []feature.CommandSpec) (string, CommandList) {
	return cmdkernel.Key(observed), CommandList{Builtins: builtins, Users: users}
}
