package app

// Cross-feature coordination. Resolve the page's displayed diff options against its reading
// preferences.

import (
	"fmt"
	"strconv"
	"strings"
	"xggit/internal/diffreading"
	"xggit/internal/feature/body"
	"xggit/internal/filereading"
	"xggit/internal/historyread"

	"github.com/egoist/mygo/ui"
)

func validDiffContext(v string) string { return body.ValidContext(v) }
func (a *App) pageDiffContext(p *page) string {
	return p.fileBody.EffectiveContext(a.effectiveReadingOptions(p).Context)
}
func diffContextLabel(c *ui.Context, value string) string {
	if value == "full" {
		return tr(c, "全文")
	}
	return fmt.Sprintf(tr(c, "%s 行"), value)
}
func (a *App) fileBodyDiffOptions(p *page) filereading.DiffOptions {
	n, _ := strconv.Atoi(a.pageDiffContext(p))
	if n == 0 {
		n = -1
	}
	return filereading.DiffOptions{Layout: a.effectiveReadingOptions(p).Layout, ContextLines: n, ExpansionLines: diffreading.ExpansionLines, Dynamic: p.bodyDocumentValue().Values().FullPatch}
}
func (a *App) configurePageDiff(p *page) {
	if p == nil {
		return
	}
	if p.fileBody.Model() != nil {
		reading := p.fileBody.Reading()
		reading.Diff.ExpandUnchanged = a.pageDiffContext(p) == "full"
		p.fileBody = p.fileBody.WithReading(reading)
	}
}

type UIDiffSource = body.UIDiffSource
type UIDiffState = body.UIDiffState

func (p *page) diffSources() []UIDiffSource {
	if p.repo == nil || p.Scope != "" || !historyread.FixedRevision(p.Comparison.Old) || !historyread.FixedRevision(p.Comparison.New) || p.currentPath == "" {
		return nil
	}
	_, old := automationDiffSource(p, true)
	_, next := automationDiffSource(p, false)
	if strings.HasPrefix(p.file.Status, "A") || p.Comparison.Old == p.repo.EmptyTree {
		old = ""
	}
	if strings.HasPrefix(p.file.Status, "D") {
		next = ""
	}
	return []UIDiffSource{{Side: "old", Revision: p.Comparison.Old, Path: old}, {Side: "new", Revision: p.Comparison.New, Path: next}}
}

func (a *App) diffUIState(p *page) *UIDiffState {
	if detailTargetPending(p) || !p.hasDiff() {
		return nil
	}
	return p.fileBody.DiffReport(p.fileBodyReadingValue(), a.fileBodyDiffOptions(p), a.diffReadingToken(p), a.pageDiffContext(p), p.diffSources())
}
