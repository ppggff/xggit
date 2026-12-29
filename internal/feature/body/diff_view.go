package body

import (
	"fmt"
	"strconv"
	"strings"

	"xggit/internal/cmdkernel"
	"xggit/internal/diffreading"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/readtarget"
)

func ContextLabel(value string, text func(string) string) string {
	if value == "full" {
		return text("全文")
	}
	return fmt.Sprintf(text("%s 行"), value)
}

// DiffOptions uses the page override before the fallback preference.
// A missing or nonnumeric context is the unbounded full-file view.
func (s State) DiffOptions(layout int, fallback string) filereading.DiffOptions {
	n, _ := strconv.Atoi(s.EffectiveContext(fallback))
	if n == 0 {
		n = -1
	}
	return filereading.DiffOptions{Layout: layout, ContextLines: n, ExpansionLines: diffreading.ExpansionLines, Dynamic: s.model != nil && s.model.Document().Values().FullPatch}
}

// DiffSources preserves the old path on renames and represents missing
// sides with an empty path, keeping both revisions in the public output.
func DiffSources(t readtarget.ReadingTarget, file gitread.File, currentPath, emptyTree string) []UIDiffSource {
	if t.Scope != "" || !historyread.FixedRevision(t.Comparison.Old) || !historyread.FixedRevision(t.Comparison.New) || currentPath == "" {
		return nil
	}
	_, old := t.LoadedDiffSource(file, currentPath, true)
	_, next := t.LoadedDiffSource(file, currentPath, false)
	if strings.HasPrefix(file.Status, "A") || t.Comparison.Old == emptyTree {
		old = ""
	}
	if strings.HasPrefix(file.Status, "D") {
		next = ""
	}
	return []UIDiffSource{{Side: "old", Revision: t.Comparison.Old, Path: old}, {Side: "new", Revision: t.Comparison.New, Path: next}}
}

// DocumentKey separates the mounted document from a particular command
// request. Preserve the field order of both existing token formats.
type DocumentKey struct {
	Run, Path, Revision string
	Version             uint64
	Comparison          gitread.Comparison
	Mode, Side          int
}

func (k DocumentKey) Native(instance uint64, source, scope string) string {
	return cmdkernel.Key([]any{k.Run, instance, k.Version, k.Path, k.Revision, source, k.Comparison, k.Mode, k.Side, scope})
}

func (k DocumentKey) Diff(page string, model *filereading.Model, file, detail uint64) string {
	return cmdkernel.Key([]any{k.Run, page, k.Path, k.Revision, k.Comparison, k.Version, fmt.Sprintf("%p", model), file, detail, k.Mode, k.Side})
}

func (s State) DiffAt(pose filebodyview.Reading) diffreading.State {
	return diffreading.State{Context: s.context, Full: s.full, Revealed: pose.Diff.Revealed}
}
func (p Page) DiffTokenAt(pose filebodyview.Reading) string {
	return "diff:" + cmdkernel.Key(p.DiffSummary(p.State.DiffAt(pose)))
}
