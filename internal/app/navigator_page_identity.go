package app

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"xggit/internal/searchread"

	"xggit/internal/gitread"
)

const pageTargetVersion = 1
const pageTargetBudget = 16 << 10

// This is target metadata, not a closed page snapshot or result payload.
// Large queries/subsets keep their complete digest but omit the metadata.
type navPageTarget struct {
	Kind       string              `json:"kind"`
	Side       int                 `json:"side,omitempty"`
	Revision   string              `json:"revision,omitempty"`
	Name       string              `json:"name,omitempty"`
	Path       string              `json:"path,omitempty"`
	Scope      string              `json:"scope,omitempty"`
	Artifact   string              `json:"artifact,omitempty"`
	Comparison *gitread.Comparison `json:"comparison,omitempty"`
	Query      *gitread.Query      `json:"query,omitempty"`
	Text       string              `json:"text,omitempty"`
	Regexp     bool                `json:"regexp,omitempty"`
	Subset     []searchread.Target `json:"subset,omitempty"`
}
type pageIdentity struct {
	key, path string
	target    *navPageTarget
	version   int
}

func clonePageTarget(v *navPageTarget) *navPageTarget {
	if v == nil {
		return nil
	}
	out := *v
	if v.Query != nil {
		q := cloneUIQuery(*v.Query)
		out.Query = &q
	}
	if v.Comparison != nil {
		c := *v.Comparison
		out.Comparison = &c
	}
	out.Subset = slices.Clone(v.Subset)
	return &out
}
func pageTargetKey(t *navPageTarget) (string, []byte) {
	data, _ := json.Marshal(t)
	sum := sha256.Sum256(data)
	return "page:v1:" + hex.EncodeToString(sum[:]), data
}
func canonicalPageQuery(q gitread.Query) gitread.Query {
	q = cloneSearchQuery(q) // Pagination is reading state.
	if q.Kind == "" {
		q.Kind = "提交"
	}
	if q.Order == "" {
		q.Order = "date"
	}
	slices.Sort(q.Tips)
	q.Tips = slices.Compact(q.Tips)
	slices.Sort(q.Exact)
	q.Exact = slices.Compact(q.Exact)
	slices.SortFunc(q.Filters, func(a, b gitread.HistoryFilter) int {
		if n := strings.Compare(a.Path, b.Path); n != 0 {
			return n
		}
		if n := strings.Compare(a.Since, b.Since); n != 0 {
			return n
		}
		return strings.Compare(a.Until, b.Until)
	})
	q.Filters = slices.Compact(q.Filters)
	if len(q.Tips) == 0 {
		q.Tips = nil
	}
	if len(q.Exact) == 0 {
		q.Exact = nil
	}
	if len(q.Filters) == 0 {
		q.Filters = nil
	}
	return q
}
func pendingPageTarget(p *page) *savedPage {
	for _, v := range []*savedPage{p.restore, p.restoreIdentity, p.restoreSearch, p.restoreDetail} {
		if v != nil {
			return v
		}
	}
	return nil
}

// A temporary inspection changes the detail pane, not the tab that
// navigation and workspace restoration must reconstruct.
func (p *page) comparisonTarget() (gitread.Comparison, string, string, int) {
	if v := p.comparisonInspection; v != nil {
		s := &v.saved
		return s.Comparison, s.Scope, s.SinglePath, s.Side
	}
	return p.comparison, p.scope, p.singlePath, p.side
}

func singleComparePath(p *page) string {
	if p.kind != "compare" {
		return ""
	}
	c, _, path, _ := p.comparisonTarget()
	if path != "" || c.Old != "" {
		return path
	}
	if p.currentPath != "" {
		return p.currentPath
	}
	if len(p.files) == 1 {
		return p.files[0].Path
	}
	return ""
}

func buildPageTarget(p *page) *navPageTarget {
	if p == nil {
		return nil
	}
	t := &navPageTarget{Kind: p.kind}
	switch p.kind {
	case "history", "revision":
		q := canonicalPageQuery(p.query)
		t.Query = &q
	case "tag":
		t.Name, t.Revision = p.queryText, p.sourceRev
		if p.tag != nil && p.tag.OID != "" {
			t.Revision = p.tag.OID
		}
		if t.Name == "" || !fixedFileRevision(t.Revision) {
			return nil
		}
	case "stash":
		t.Revision = p.commit.OID
		if t.Revision == "" {
			if v := pendingPageTarget(p); v != nil {
				t.Revision = v.Commit
			}
		}
		if t.Revision == "" {
			return nil
		}
	case "artifact":
		t.Artifact = p.artifactKind
		c := p.comparison
		t.Comparison = &c
		if t.Artifact == "mail-patch" {
			t.Revision = p.commit.OID
			if t.Revision == "" {
				if v := pendingPageTarget(p); v != nil {
					t.Revision = v.Commit
				}
			}
		}
		if t.Artifact == "" {
			return nil
		}
	case "compare":
		c, scope, single, side := p.comparisonTarget()
		t.Comparison = &c
		t.Scope = scope
		t.Path = singleComparePath(p)
		if single != "" {
			t.Side = side
		}
		if c.Old == "" && (c.New == "" || t.Path == "") {
			return nil
		}
	case "working":
		t.Scope = p.scope
	case "search":
		t.Revision = p.sourceRev
		if p.searchReading.index != nil {
			t.Text, t.Regexp = p.searchReading.text, p.searchReading.regexp
		} else if v := pendingPageTarget(p); v != nil && restoreCodeSearch(*v) {
			copy := *v
			normalizeLegacySearch(&copy)
			t.Text, t.Regexp = copy.AppliedSearch, copy.AppliedSearchRegexp
		} else if f := failedQuery(p); f != nil && f.Kind == "code" {
			t.Text, t.Regexp = f.Query.Text, f.Query.Regexp
		} else {
			return nil
		}
		if t.Revision == "" {
			return nil
		}
		t.Subset = slices.Clone(p.searchSubset)
		slices.SortFunc(t.Subset, func(a, b searchread.Target) int {
			if n := strings.Compare(a.Path, b.Path); n != 0 {
				return n
			}
			return cmp.Compare(a.Line, b.Line)
		})
		t.Subset = slices.Compact(t.Subset)
		if len(t.Subset) == 0 {
			t.Subset = nil
		}
	default:
		return nil
	}
	return t
}
func pageIdentityFor(p *page) pageIdentity {
	if p == nil {
		return pageIdentity{}
	}
	switch p.kind {
	case "file":
		rev := p.sourceRev
		if len(p.query.Tips) == 1 {
			rev = p.query.Tips[0]
		}
		return pageIdentity{key: rev, path: p.queryPath}
	case "blame":
		return pageIdentity{key: p.sourceRev, path: p.queryPath}
	}
	t := buildPageTarget(p)
	if t == nil {
		return pageIdentity{}
	}
	key, _ := pageTargetKey(t)
	return pageIdentity{key: key, path: t.Path, target: t, version: pageTargetVersion}
}
func validVisitTarget(v navVisit) string {
	if v.TargetVersion == 0 {
		if v.PageTarget != nil {
			return "最近页面目标无效"
		}
		if v.PageKind == "file" || v.PageKind == "blame" {
			return ""
		}
		return "旧记录缺少完整页面目标，请重新访问页面"
	}
	if v.TargetVersion != pageTargetVersion {
		return "页面目标版本不受支持"
	}
	if v.PageKind == "file" || v.PageKind == "blame" {
		return "最近页面目标无效"
	}
	if !strings.HasPrefix(v.Target, "page:v1:") || len(v.Target) != len("page:v1:")+64 {
		return "最近页面目标无效"
	}
	if _, err := hex.DecodeString(strings.TrimPrefix(v.Target, "page:v1:")); err != nil {
		return "最近页面目标无效"
	}
	if v.PageTarget != nil {
		key, data := pageTargetKey(v.PageTarget)
		if key != v.Target || v.PageTarget.Kind != v.PageKind || v.PageTarget.Path != v.Path || len(data) > pageTargetBudget {
			return "最近页面目标无效"
		}
	}
	return ""
}
func pageVisitKey(kind, target, path string) string { return navID(kind, target, path) }
func recentPageIndex(s *session, visits []navVisit) map[string]*page {
	out := map[string]*page{}
	kinds := map[string]bool{}
	for _, v := range visits {
		if v.Kind == "page" && v.Common == s.repo.Identity() && v.Worktree == s.repo.Path {
			kinds[v.PageKind] = true
		}
	}
	for _, p := range s.pages.All() {
		if p.repo == nil || !kinds[p.kind] || p.repo.Identity() != s.repo.Identity() || p.repo.Path != s.repo.Path {
			continue
		}
		id := pageIdentityFor(p)
		if id.key == "" {
			continue
		}
		key := pageVisitKey(p.kind, id.key, id.path)
		if out[key] == nil || p == s.current() {
			out[key] = p
		}
	}
	return out
}
func (a *App) recentPageOwnerReason(s *session, v navVisit) string {
	if s == nil || s.repo == nil || s != a.current() || s.current() == nil || s.unavailable != nil || v.Common != s.repo.Identity() || v.Worktree != s.repo.Path {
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
func (a *App) recentPageStatus(s *session, v navVisit, index map[string]*page) (*page, string) {
	if reason := a.recentPageOwnerReason(s, v); reason != "" {
		return nil, reason
	}
	if reason := validVisitTarget(v); reason != "" {
		return nil, reason
	}
	if v.TargetVersion == 0 {
		if _, err := a.recentPageVisit(s, recentPageID(v)); err != nil {
			return nil, err.Error()
		}
	}
	if p := index[pageVisitKey(v.PageKind, v.Target, v.Path)]; p != nil {
		return p, ""
	}
	if v.PageKind == "file" || v.PageKind == "blame" {
		return nil, ""
	}
	return nil, recentTypedRebuildReason(v)
}
func boundedRecentLabel(s string) string {
	s = strings.ToValidUTF8(s, "�")
	if len(s) <= 512 {
		return s
	}
	return strings.ToValidUTF8(s[:512], "") + "…"
}

func recentTargetDetail(v navVisit) string {
	if v.TargetVersion == 0 {
		return strings.Trim(strings.Join([]string{v.Target, v.Path}, " · "), " ·")
	}
	t := v.PageTarget
	if t == nil {
		return v.Label
	}
	parts := []string{t.Name, t.Revision, t.Path, t.Scope, t.Artifact, t.Text}
	if t.Comparison != nil {
		parts = append(parts, t.Comparison.Old+" → "+t.Comparison.New, t.Comparison.Scope)
	}
	if t.Query != nil {
		parts = append(parts, t.Query.Text, t.Query.Path, t.Query.Since, t.Query.Until)
		parts = append(parts, t.Query.Tips...)
	}
	out := []string{}
	for _, s := range parts {
		if s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, " · ")
}
