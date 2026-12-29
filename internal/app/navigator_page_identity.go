package app

// Cross-feature coordination. Each registered page kind supplies its reading locator or the
// detached values needed to restore that target.

import (
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/pages"
	"xggit/internal/feature/search"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

type navPageTarget = navigator.PageTarget
type navVisit = navigator.Record
type navPending = navigator.Pending[*session, *page]
type navRecents = navigator.Recents

type pageIdentity = navigator.PageIdentity

func queryTarget(p *page) *navPageTarget { return navigator.QueryTarget(p.Kind(), p.timeline.Query()) }
func comparisonTarget(p *page) *navPageTarget {
	return navigator.ComparisonTarget(p.navigationTarget())
}
func (p *page) pendingCommitID() string {
	if v := pages.PendingReading(p.restoreSnapshot(), p.listTarget()); v != nil {
		return v.Commit
	}
	return ""
}
func stashTarget(p *page) *navPageTarget {
	return navigator.StashTarget(p.CommitID(), p.pendingCommitID)
}
func artifactTarget(p *page) *navPageTarget {
	return navigator.ArtifactTarget(p.fileBody.ArtifactKind(), p.Comparison(), p.CommitID(), p.pendingCommitID)
}
func tagTarget(p *page) *navPageTarget {
	return navigator.TagTarget(p.tag.Name(), p.SourceRevision(), p.tagContent.Info().OID)
}
func searchTarget(p *page) *navPageTarget {
	query, ok := p.search.ReadingQuery(func() (search.Query, bool) {
		v := pages.PendingReading(p.restoreSnapshot(), p.listTarget())
		if v == nil {
			return search.Query{}, false
		}
		return v.savedSearch.SavedReadingQuery(v.Kind, v.Inputs != nil, v.SearchText, v.Query.Text)
	}, func() (string, search.Query) {
		if failed := failedQuery(p); failed != nil {
			return failed.Kind, search.Query{Text: failed.Query.Text, Regexp: failed.Query.Regexp}
		}
		return "", search.Query{}
	})
	if !ok {
		return nil
	}
	return navigator.SearchTarget(p.SourceRevision(), query.Text, query.Regexp, p.search.Subset())
}
func fileLocator(p *page) (revision, path string) { return p.timeline.FileLocator(p.SourceRevision()) }
func pageIdentityFor(p *page) pageIdentity {
	if p == nil {
		return pageIdentity{}
	}
	b := p.behavior()
	return navigator.Identify(p, b.locator, b.target)
}

func recentPageIndex(s *session, visits navRecents) map[navigator.ReadingKey]*page {
	return navigator.ReaderIndex(s.repo, visits, s.pages.Len(), s.pages.At, func(p *page) (*gitread.Repo, pagekind.Kind) { return p.repo, p.Kind() },
		func(p *page) navigator.ReadingKey { return p.readingKey() }, func(p *page) string { return p.savedReaderLocation() }, s.showsReader, readingPending)
}
func (a *App) recentOwner(s *session) navigator.VisitOwner {
	if s == nil || s.repo == nil {
		return navigator.VisitOwner{}
	}
	return navigator.VisitOwner{Ready: s == a.current() && s.current() != nil && !s.unavailable.Present(), Common: s.repo.Identity(), Worktree: s.repo.Path, Source: func() (string, bool) {
		return a.navigatorSourceID(s.repo.Location())
	}}
}
func (a *App) recentPageStatus(s *session, v navVisit, index map[navigator.ReadingKey]*page) (*page, string) {
	return navigator.PageStatus(a.recentOwner(s), v, index, func(id string) error { _, err := a.recentPageVisit(s, id); return err }, recentTypedRebuildReason)
}
