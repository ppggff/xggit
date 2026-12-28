package app

// Cross-feature coordination. Each registered page kind supplies its reading locator or the
// detached values needed to restore that target.

import (
	"xggit/internal/feature/navigator"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

type navPageTarget = navigator.PageTarget
type navVisit = navigator.Record
type navPending = navigator.Pending[*session, *page]
type navRecents = navigator.Recents

type pageIdentity struct {
	key, path string
	target    *navPageTarget
	version   int
}

func pendingPageTarget(p *page) *savedPage {
	if v := p.restoreSnapshot(); v != nil {
		return v
	}
	return p.listTarget()
}

func buildPageTarget(p *page) *navPageTarget {
	if p == nil {
		return nil
	}
	t := &navPageTarget{Kind: p.Kind()}
	if describe := p.behavior().target; describe == nil || !describe(p, t) {
		return nil
	}
	return t
}

func queryTarget(p *page, t *navPageTarget) bool {
	q := navigator.CanonicalQuery(p.timeline.Query())
	t.Query = &q
	return true
}
func workingTarget(p *page, t *navPageTarget) bool {
	t.Scope = p.Scope()
	return true
}
func comparisonTarget(p *page, t *navPageTarget) bool {
	v := navigator.ComparisonTarget(p.navigationTarget())
	if v == nil {
		return false
	}
	*t = *v
	return true
}
func stashTarget(p *page, t *navPageTarget) bool {
	t.Revision = targetCommit(p)
	return t.Revision != ""
}

// targetCommit is the commit a page shows, or will show once it is restored.
func targetCommit(p *page) string {
	if p.CommitID() == "" {
		if v := pendingPageTarget(p); v != nil {
			return v.Commit
		}
	}
	return p.CommitID()
}
func artifactTarget(p *page, t *navPageTarget) bool {
	c := p.Comparison()
	t.Artifact, t.Comparison = p.fileBody.ArtifactKind(), &c
	if t.Artifact == "mail-patch" {
		t.Revision = targetCommit(p)
	}
	return t.Artifact != ""
}
func tagTarget(p *page, t *navPageTarget) bool {
	t.Name, t.Revision = p.tag.Name(), p.SourceRevision()
	if oid := p.tagContent.Info().OID; oid != "" {
		t.Revision = oid
	}
	return t.Name != "" && historyread.FixedRevision(t.Revision)
}
func searchTarget(p *page, t *navPageTarget) bool {
	t.Revision = p.SourceRevision()
	if query, shown := p.search.Query(), p.search.Shown(); shown {
		t.Text, t.Regexp = query.Text, query.Regexp
	} else if next, waiting := p.search.Waiting(); waiting {
		t.Text, t.Regexp = next.Query.Text, next.Query.Regexp
	} else if v := pendingPageTarget(p); v != nil && v.savedSearch.ShouldRestore(v.Inputs != nil) {
		copy := *v
		copy.savedSearch = copy.savedSearch.WithLegacySearch(copy.Kind, copy.Inputs != nil, copy.SearchText, copy.Query.Text)
		t.Text, t.Regexp = copy.AppliedSearch, copy.AppliedSearchRegexp
	} else if f := failedQuery(p); f != nil && f.Kind == "code" {
		t.Text, t.Regexp = f.Query.Text, f.Query.Regexp
	} else {
		return false
	}
	if t.Revision == "" {
		return false
	}
	t.Subset = navigator.CanonicalSubset(p.search.Subset())
	return true
}

func fileLocator(p *page) (revision, path string) {
	if p.timeline.TipCount() == 1 {
		return p.timeline.Tip(0), p.timeline.Criteria().Path
	}
	return p.SourceRevision(), p.timeline.Criteria().Path
}
func blameLocator(p *page) (revision, path string) { return p.SourceRevision(), p.CurrentPath() }

func pageIdentityFor(p *page) pageIdentity {
	if p == nil {
		return pageIdentity{}
	}
	if locate := p.behavior().locator; locate != nil {
		revision, path := locate(p)
		return pageIdentity{key: revision, path: path}
	}
	t := buildPageTarget(p)
	if t == nil {
		return pageIdentity{}
	}
	key, _ := navigator.TargetKey(t)
	return pageIdentity{key: key, path: t.Path, target: t, version: navigator.TargetVersion}
}
func recentPageIndex(s *session, visits navRecents) map[navigator.ReadingKey]*page {
	out := map[navigator.ReadingKey]*page{}
	kinds := map[pagekind.Kind]bool{}
	for _, v := range visits.All() {
		if v.Kind == "page" && v.Common == s.repo.Identity() && v.Worktree == s.repo.Path {
			kinds[v.PageKind] = true
		}
	}
	for _, p := range s.pages.All() {
		if p.repo == nil || !kinds[p.Kind()] || p.repo.Identity() != s.repo.Identity() || p.repo.Path != s.repo.Path {
			continue
		}
		key := p.readingKey()
		if !key.Valid() {
			continue
		}
		if saved := pendingPageTarget(p); saved != nil && saved.Path != "" && saved.Path != p.repo.Location() {
			continue
		}
		if navigator.PreferReader(out[key], p, s.showsReader, readingPending) {
			out[key] = p
		}
	}
	return out
}
func (a *App) recentPageOwnerReason(s *session, v navVisit) string {
	if s == nil || s.repo == nil || s != a.current() || s.current() == nil || s.unavailable.Present() || v.Common != s.repo.Identity() || v.Worktree != s.repo.Path {
		return "当前仓库已变化，请重新选择"
	}
	if v.SourceID != "" {
		ref, ok := a.catalogLookup(s.repo.Location())
		if !ok || ref.SourceID != v.SourceID {
			return "仓库来源已变化，请重新选择"
		}
	}
	return ""
}
func (a *App) recentPageStatus(s *session, v navVisit, index map[navigator.ReadingKey]*page) (*page, string) {
	if reason := a.recentPageOwnerReason(s, v); reason != "" {
		return nil, reason
	}
	if reason := navigator.InvalidTarget(v); reason != "" {
		return nil, reason
	}
	if v.TargetVersion == 0 {
		if _, err := a.recentPageVisit(s, navigator.RecordID(v)); err != nil {
			return nil, err.Error()
		}
	}
	if p := index[v.ReadingKey()]; p != nil {
		return p, ""
	}
	if v.PageKind.Traits().ByPath {
		return nil, ""
	}
	return nil, recentTypedRebuildReason(v)
}
