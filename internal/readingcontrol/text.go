package readingcontrol

import (
	"fmt"
	"slices"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui/editor"
)

// Text is an immutable text index. It owns no native component or canonical
// reading state. Each calculation receives a detached value from its owner.
type Text struct {
	buffer *editor.Buffer
	search stdreader.FindSummaryCache
}

type TextView struct {
	Reading                     stdreader.ReadingState
	Cursor, GoTo                editor.Pos
	HasGoTo                     bool
	LineCount, Matches, Current int
	FindError                   string
}

func CloneReading(value stdreader.ReadingState) stdreader.ReadingState {
	value.Selections = slices.Clone(value.Selections)
	value.FindScope = slices.Clone(value.FindScope)
	value.Folds = slices.Clone(value.Folds)
	if value.GoToOrigin != nil {
		origin := *value.GoToOrigin
		value.GoToOrigin = &origin
	}
	return value
}

// Placed takes selection and scroll position from a component. Searching and
// going to a line belong to commands.
func Placed(chosen, seen stdreader.ReadingState) stdreader.ReadingState {
	chosen.Selections = slices.Clone(seen.Selections)
	chosen.X, chosen.Y = seen.X, seen.Y
	chosen.AnchorLine, chosen.AnchorOffset = seen.AnchorLine, seen.AnchorOffset
	return chosen
}

func NewText(text string) *Text { return &Text{buffer: editor.NewBuffer(text)} }

// NewCodeText adds an immutable language index for explicit code-fold actions.
func NewCodeText(path, text string) *Text {
	t := NewText(text)
	t.buffer.SetLanguage(editor.LanguageFor(path))
	return t
}

func (t *Text) String() string { return t.buffer.String() }
func (t *Text) Len() int       { return t.buffer.Len() }

func (t *Text) View(reading stdreader.ReadingState) TextView {
	state := &stdreader.State{State: editor.State{Buffer: t.buffer, ReadOnly: true, NoFolding: true}}
	state.RestoreReading(CloneReading(reading))
	control := state.ReadingControl()
	v := TextView{Cursor: control.CursorPos(), LineCount: control.LineCount(), Current: -1}
	v.Reading = CloneReading(state.SnapshotReading())
	if v.Reading.FindOpen {
		v.Matches, v.Current, v.FindError = t.search.Summary(control)
	}
	v.GoTo, v.HasGoTo = control.GoToTarget()
	return v
}

// Plan retains a possible invalid GoTo draft prefix alongside the failure. The
// command owner decides whether that actual prefix is a publishable effect.
func (t *Text) Plan(reading stdreader.ReadingState, request Request) (stdreader.ReadingState, error) {
	state := &stdreader.State{State: editor.State{Buffer: t.buffer, ReadOnly: true, NoFolding: true}}
	state.RestoreReading(CloneReading(reading))
	err := Apply(state.ReadingControl(), state, request)
	return CloneReading(state.SnapshotReading()), err
}

// PlanCode computes explicit code reading changes without a mounted editor.
func (t *Text) PlanCode(reading stdreader.ReadingState, mode string, line int) (stdreader.ReadingState, error) {
	state := &stdreader.State{State: editor.State{Buffer: t.buffer, ReadOnly: true}}
	state.RestoreReading(CloneReading(reading))
	switch mode {
	case "fold-all":
		state.Run(editor.FoldAll)
	case "unfold-all":
		state.Run(editor.UnfoldAll)
	case "toggle-fold", "reveal":
		if line < 1 || line > t.buffer.LineCount() {
			return stdreader.ReadingState{}, fmt.Errorf("行号超出定义范围")
		}
		if mode == "reveal" {
			state.GoTo(editor.Pos{Line: line - 1})
		} else if slices.Contains(state.Folded(), line-1) {
			state.Unfold(line - 1)
		} else {
			state.Fold(line - 1)
		}
	default:
		return stdreader.ReadingState{}, fmt.Errorf("未知代码阅读操作")
	}
	return CloneReading(state.SnapshotReading()), nil
}

// TextLifetime identifies one mounted reader, independently of edits to
// its contents. It is shared by projection and native observation.
func TextLifetime(run, scope, lifetime string) string { return run + ":" + scope + ":" + lifetime }
