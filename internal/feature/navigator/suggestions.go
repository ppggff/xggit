package navigator

import (
	"fmt"
	"strings"
)

// Return only new rows. The source is read-only and may be omitted if
// the query has already ruled out every candidate.
func Suggestions[O, P comparable](source []Candidate[O, P], query string, s Context[O], t func(string) string) []Candidate[O, P] {

	if !s.present() {
		return nil
	}
	q := strings.TrimSpace(query)
	if q == "" || strings.HasPrefix(q, ">") {
		return nil
	}
	if Hash(q) != "" {
		for i := range source {
			if source[i].Kind == "commit" && source[i].Target == q {
				return nil
			}
		}
		v := Candidate[O, P]{Kind: "commit", Title: t("定位提交 ") + q, Detail: s.Worktree + t(" · 按 Enter 后解析提交 ID"), Target: q, Owner: s.Owner, Common: s.Common, Worktree: s.Worktree}
		v.ID = v.Key("", "")
		return []Candidate[O, P]{v}
	}
	scorer := newScorer[O, P](q)
	for i := range source {
		if _, ok := scorer.score(&source[i]); ok {
			return nil
		}
	}
	fallback := make([]Candidate[O, P], 0, 2)
	for _, cmd := range []struct{ id, label string }{{"search-history", "在当前历史中搜索"}, {"search-code", "在当前版本代码中搜索"}} {
		v := Candidate[O, P]{Kind: "command", Title: fmt.Sprintf("%s %s", t(cmd.label), q), Detail: s.Worktree, Target: q, Command: cmd.id, Owner: s.Owner, Common: s.Common, Worktree: s.Worktree}
		v.ID = v.Key("", "")
		fallback = append(fallback, v)
	}
	return fallback
}
