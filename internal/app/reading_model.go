package app

// Cross-feature coordination. Join the stored target, navigation key and current page without
// publishing an inspection as a new tab.

import (
	"xggit/internal/feature/cli"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/pages"

	"xggit/internal/feature"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

func (s *savedPage) target() readtarget.ReadingTarget {
	return readReadingDestinationFields(s).Target()
}
func saveTarget(s *savedPage, v readtarget.ReadingTarget) {
	writeReadingDestinationFields(s, readReadingDestinationFields(s).WithReading(v))
}
func (p *page) persistentTarget() readtarget.ReadingTarget {
	return p.compare.PersistentTarget(p.ReadingTarget())
}
func (p *page) displayedReading() cli.ReadingAddress { return p.readingOnSide("") }
func (p *page) readingOnSide(side string) cli.ReadingAddress {
	v := cli.DisplayedReading{Commit: p.CommitID(), Old: p.Comparison().Old, New: p.Comparison().New, Scope: p.Scope(), Path: p.CurrentPath(),
		SourcePath: p.SourcePath(), Revision: p.SourceRevision(), Preview: p.Preview(), Source: p.hasSource(), Diff: p.hasDiff()}
	return v.OnSide(side, func() bool { return p.fileBodyReadingValue().Diff.OldActive }, func(old bool) (string, string) { return automationDiffSource(p, old) })
}
func (p *page) navigationTarget() readtarget.ReadingTarget {
	return p.NavigationTarget(p.persistentTarget(), p.files.Len(), func() string { return p.files.First().Path })
}
func (p *page) readingKey() navigator.ReadingKey {
	id := pageIdentityFor(p)
	return navigator.KeyForReading(p.repo.Identity(), p.repo.Path, p.Kind(), id.Key, id.Path, id.Target)
}
func (p *page) savedReaderLocation() string {
	if saved := pages.PendingReading(p.restoreSnapshot(), p.listTarget()); saved != nil {
		return saved.Path
	}
	return ""
}
func (p *page) matchesReading(k navigator.ReadingKey) bool {
	return p != nil && k.Matches(p.repo, p.Kind(), p.savedReaderLocation, p.readingKey)
}

// Both explicit navigation and receipt-driven recents need the same virtual
// target for a history selection. It never becomes an installed page.
func (a *App) comparisonVisitPage(p *page) *page {
	if p.Kind() == pagekind.Compare {
		return p
	}
	t := readtarget.ReadingTarget{Comparison: p.persistentTarget().Comparison}
	return pageProjection(p.repo, pages.State{}.WithKind(pagekind.Compare).WithTarget(t).WithTitle(a.short(t.Comparison.Old)+" ↔ "+a.short(t.Comparison.New)))
}

func visitReading(saved *savedPage) navigator.SavedReading {
	v := navigator.SavedReading{Commit: saved.Commit, Target: saved.target(), Parent: saved.Parent, Query: saved.Query, Selected: saved.Selected}
	if saved.Reading != nil {
		v.Cursor = saved.Reading.HistoryCursor
	}
	return v
}

// A commit of a comparison has its own list of files, not the one file that
// the comparison may be limited to.
func (p *page) unlimitTarget() {
	target := p.ReadingTarget()
	target.SinglePath = ""
	p.installPageState(p.WithTarget(target))
}

func (p *page) configureReading(next feature.ConfigurationSummary, swap bool) {
	p.installTarget(p.ReadingTarget().Configured(next.Comparison, next.Scope, swap, p.File()))
}

func (p *page) installTarget(next readtarget.ReadingTarget) {
	title := p.ReadingTarget().FileTitle(p.Title(), next)
	p.installPageState(p.WithTitle(title).WithTarget(next))
}

func (s *session) showsReader(p *page) bool { return s.current() == p }
