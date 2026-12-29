package history

import (
	"xggit/internal/pagekind"
)

// CommandPath identifies the decision being prepared. The host still binds
// a coordinator for each declared operation and rechecks its live owner.
type CommandPath uint8

const (
	UnsupportedCommand CommandPath = iota
	DisplayCommand
	LocationCommand
	LoadCommand
	FoldCommand
	ScopeEdit
	InputsCommand
	StepCommand
	FileCommand
	MainCommand
	IdentityCommand
	RelatedCommand
)

func (v Plan) CommandPath() CommandPath {
	switch v.Command {
	case "history.find", "history.background", "history.columns":
		return DisplayCommand
	case "history.latest", "history.locate":
		return LocationCommand
	case "history.load":
		return LoadCommand
	case "history.fold":
		return FoldCommand
	case "history.order", "history.condition.remove", "history.scope":
		return ScopeEdit
	case "history.search", "history.filter.add", "history.filters.clear":
		return InputsCommand
	case "search.navigate":
		return StepCommand
	case "file.history.configure":
		return FileCommand
	case "history.main":
		return MainCommand
	case "identity.search":
		return IdentityCommand
	case "history.related.open":
		return RelatedCommand
	}
	return UnsupportedCommand
}
func (p CommandPath) RequiresClearPanel() bool {
	return p == StepCommand || p == FileCommand || p == FoldCommand
}
func (p CommandPath) Inline() bool { return p == FileCommand || p == FoldCommand }
func (v Plan) StepDelta() int {
	if v.Direction == "previous" {
		return -1
	}
	return 1
}
func (v Plan) CodeDestination(inputs *InputChange, kind pagekind.Kind) bool {
	return inputs != nil && v.Command == "history.search" && inputs.Kind() == "版本代码" && kind != pagekind.Search
}
func IsOrder(id string) bool { return id == "history.order" }
