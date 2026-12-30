package navigator

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"
	"xggit/internal/gitread"
	"xggit/internal/historyorder"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/searchread"
)

type Record struct {
	Common, Worktree, Kind, Target, Path, Label string
	PageKind                                    pagekind.Kind
	SourceID                                    string
	TargetVersion                               int         `json:",omitempty"`
	PageTarget                                  *PageTarget `json:",omitempty"`
}

const TargetVersion = 1
const TargetBudget = 16 << 10

// This is target metadata, not a closed page snapshot or result payload.
// Large queries/subsets keep their complete digest but omit the metadata.
type PageTarget struct {
	Kind       pagekind.Kind       `json:"kind"`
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

func CloneTarget(v *PageTarget) *PageTarget {
	if v == nil {
		return nil
	}
	out := *v
	if v.Query != nil {
		q := *v.Query
		q.Tips = slices.Clone(q.Tips)
		q.Exact = slices.Clone(q.Exact)
		q.Filters = slices.Clone(q.Filters)
		out.Query = &q
	}
	if v.Comparison != nil {
		c := *v.Comparison
		out.Comparison = &c
	}
	out.Subset = slices.Clone(v.Subset)
	return &out
}
func TargetKey(t *PageTarget) (string, []byte) {
	data, _ := json.Marshal(t)
	sum := sha256.Sum256(data)
	return "page:v1:" + hex.EncodeToString(sum[:]), data
}
func CanonicalQuery(q gitread.Query) gitread.Query {
	q = q.Whole() // Pagination is reading state.
	if q.Kind == "" {
		q.Kind = "提交"
	}
	if q.Order == "" {
		q.Order = historyorder.Default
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
func InvalidTarget(v Record) string {
	if v.TargetVersion == 0 {
		if v.PageTarget != nil {
			return "最近页面目标无效"
		}
		if v.PageKind.Traits().ByPath {
			return ""
		}
		return "旧记录缺少完整页面目标，请重新访问页面"
	}
	if v.TargetVersion != TargetVersion {
		return "页面目标版本不受支持"
	}
	if v.PageKind.Traits().ByPath {
		return "最近页面目标无效"
	}
	if !strings.HasPrefix(v.Target, "page:v1:") || len(v.Target) != len("page:v1:")+64 {
		return "最近页面目标无效"
	}
	if _, err := hex.DecodeString(strings.TrimPrefix(v.Target, "page:v1:")); err != nil {
		return "最近页面目标无效"
	}
	if v.PageTarget != nil {
		key, data := TargetKey(v.PageTarget)
		if key != v.Target || v.PageTarget.Kind != v.PageKind || v.PageTarget.Path != v.Path || len(data) > TargetBudget {
			return "最近页面目标无效"
		}
	}
	return ""
}

func BoundedLabel(s string) string {
	s = strings.ToValidUTF8(s, "�")
	if len(s) <= 512 {
		return s
	}
	return strings.ToValidUTF8(s[:512], "") + "…"
}

func Detail(v Record) string {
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
		parts = append(parts, t.Query.RecordedLabel(), t.Query.Path, t.Query.Since, t.Query.Until)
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
func RecordID(v Record) string {
	if v.TargetVersion != 0 {
		return ID("recent-page", v.Common, v.SourceID, v.Worktree, string(v.PageKind), fmt.Sprint(v.TargetVersion), v.Target, v.Path)
	}
	return ID("recent-page", v.Common, v.SourceID, v.Worktree, string(v.PageKind), v.Target, v.Path)
}

func validRecentHistoryPath(p string) bool {
	return !strings.ContainsRune(p, 0) && !path.IsAbs(p) && p != ".." && !strings.HasPrefix(path.Clean(p), "../")
}
func ValidHistoryQuery(q *gitread.Query) bool {
	if q == nil || len(q.Tips) == 0 || q.Skip != 0 || q.Limit != 0 {
		return false
	}
	if _, ok := historyorder.Lookup(q.Order); !ok {
		return false
	}
	if !q.ValidSearch() {
		return false
	}
	for _, ids := range [][]string{q.Tips, q.Exact} {
		for _, id := range ids {
			if !historyread.FixedRevision(id) {
				return false
			}
		}
	}
	if !validRecentHistoryPath(q.Path) || strings.ContainsRune(q.Since+q.Until, 0) {
		return false
	}
	for _, f := range q.Filters {
		if !validRecentHistoryPath(f.Path) || strings.ContainsRune(f.Since+f.Until, 0) {
			return false
		}
	}
	return true
}

func SafePath(p string) bool {
	return p != "" && p != "." && !path.IsAbs(p) && path.Clean(p) == p && p != ".." && !strings.HasPrefix(p, "../") && !strings.ContainsRune(p, 0)
}

func CanonicalSubset(rows []searchread.Target) []searchread.Target {
	targets := slices.Clone(rows)
	slices.SortFunc(targets, func(a, b searchread.Target) int {
		if n := strings.Compare(a.Path, b.Path); n != 0 {
			return n
		}
		return cmp.Compare(a.Line, b.Line)
	})
	targets = slices.Compact(targets)
	if len(targets) == 0 {
		targets = nil
	}
	return targets
}
func ValidFile(v Record) bool { return historyread.FixedRevision(v.Target) && SafePath(v.Path) }

func CaptureTarget(v *PageTarget) *PageTarget {
	if v == nil {
		return nil
	}
	_, data := TargetKey(v)
	if len(data) > TargetBudget {
		return nil
	}
	return CloneTarget(v)
}
