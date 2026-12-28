package cli

import (
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
	"xggit/internal/historyread"
	"xggit/internal/sourceread"

	"github.com/egoist/mygo/ui/editor"
)

// Reading is borrowed for a synchronous projection of the installed file.
type Reading struct {
	Model          *filereading.Model
	Blocked        bool
	Preview        int
	Path, Revision string
}

// Snapshot shares the immutable line index. Large and submodule readers never
// expose their text, even if an earlier model remains installed.
func (r Reading) Snapshot(kind string) (editor.Snapshot, bool) {
	if r.Blocked || r.Model == nil {
		return editor.Snapshot{}, false
	}
	var side string
	switch kind {
	case "file":
		side = "source"
	case "diff-old":
		side = "old"
	case "diff-new":
		side = "new"
	default:
		return editor.Snapshot{}, false
	}
	return r.Model.TextSnapshot(side)
}

// Span is inclusive and one-based on the chosen side.
type Span struct {
	Side       string
	Start, End int
}

func (r Reading) Selections(native filebodyview.Reading) []Span {
	var spans []Span
	if r.Preview == 1 && r.Model.HasSource() {
		if len(native.Code.Selections) == 0 {
			return nil
		}
		text, ok := r.Snapshot("file")
		if !ok {
			return nil
		}

		for _, v := range native.Code.Selections {
			from, to := min(v.Anchor, v.Head), max(v.Anchor, v.Head)
			if from < to {
				spans = append(spans, Span{"source", text.LineOf(from) + 1, text.LineOf(to-1) + 1})
			}
			if len(spans) == 16 {
				break
			}
		}
		return spans
	}
	if !r.Model.HasPatch() {
		return nil
	}
	if v := native.Diff; v.HasSelection {
		old := v.Selected.Side == editor.DiffOld
		if span, ok := r.diffSpan(old, v.Selected.Start, v.Selected.End); ok {
			return []Span{span}
		}
	}
	for i, v := range native.Diff.Sides {
		if len(v.Selections) == 0 {
			continue
		}
		kind := "diff-new"
		if i == 0 {
			kind = "diff-old"
		}
		text, ok := r.Snapshot(kind)
		if !ok {
			continue
		}

		for _, selected := range v.Selections {
			from, to := min(selected.Anchor, selected.Head), max(selected.Anchor, selected.Head)
			if from < to {
				if span, ok := r.diffSpan(i == 0, text.LineOf(from), text.LineOf(to-1)); ok {
					spans = append(spans, span)
				}
			}
			if len(spans) == 16 {
				return spans
			}
		}
	}
	return spans
}

func (r Reading) diffSpan(old bool, from, to int) (Span, bool) {
	lines := filebodyview.CommentLines(r.Model.Document(), old)
	if from < 0 || to < from || to >= len(lines) {
		return Span{}, false
	}
	for i := from + 1; i <= to; i++ {
		if lines[i] != lines[i-1]+1 {
			return Span{}, false
		}
	}
	side := "new"
	if old {
		side = "old"
	}
	return Span{side, lines[from], lines[to]}, true
}

// SelectedTargets limits all ranges together, including any splits made to
// stay within one response's source line budget. The lookup is owner-only.
func (b *ReferenceBook) SelectedTargets(instance, repo string, binding SourceBinding, pose int, spans []Span, identity func() string, resolve func(Span) (sourceread.Reference, ViewTarget, bool)) []ViewTarget {
	out := []ViewTarget{}
	var document string
	remaining := 16
	for _, span := range spans {
		for start := span.Start; start <= span.End && remaining > 0; start += automation.CLISourceLines {
			remaining--
			span := Span{span.Side, start, min(span.End, start+automation.CLISourceLines-1)}
			ref, target, ok := resolve(span)
			if !ok {
				continue
			}
			if document == "" {
				document = identity()
			}
			target = b.Selection(instance, repo, binding, ref, document, pose, target)
			out = append(out, target)
		}
	}
	return out
}

func (r Reading) SelectionReference(span Span, view ViewTarget, worktree func() string, line func() (collaboration.Anchor, error)) (sourceread.Reference, ViewTarget, bool) {

	view.Start, view.End, view.Side = span.Start, span.End, span.Side
	if span.Side != "source" {
		anchor, err := line()
		if err != nil {
			return sourceread.Reference{}, view, false
		}
		target := AnchorTarget(anchor)
		target.PinLine = true
		ref := sourceread.Reference{Target: target}
		if FixedSource(anchor) {
			ref.Anchor = anchor
		}
		return ref, view, true
	}
	if !automation.CLISourcePath(r.Path) {
		return sourceread.Reference{}, view, false
	}
	target := sourceread.Target{GitRequest: automation.GitRequest{Path: r.Path, Start: span.Start, End: span.End}}
	switch r.Revision {
	case "WORKTREE", "INDEX":
		target.Version, target.Worktree = "index", worktree()
		if r.Revision == "WORKTREE" {
			target.Version = "worktree"
		}
		target.SourceDigest, _ = r.Model.Document().ReadingDigests()
		return sourceread.Reference{Target: target}, view, target.SourceDigest != ""
	default:
		if !historyread.FixedRevision(r.Revision) {
			return sourceread.Reference{}, view, false
		}
		text := r.Model.Document().Values().Source
		hash := LineHash(text, span.Start, span.End)
		anchor := collaboration.Anchor{Kind: "line", Old: r.Revision, New: r.Revision, OID: r.Revision, Path: r.Path,
			Side: "new", Line: span.Start, EndLine: span.End, Context: hash}
		return sourceread.Reference{Target: AnchorTarget(anchor), Anchor: anchor}, view, hash != ""
	}
}
