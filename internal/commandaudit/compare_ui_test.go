package commandaudit

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTheComparisonOfAPageHasOneOwner(t *testing.T) {
	const host = "internal/app/comparison_pages.go"
	for _, tc := range []struct{ file, source, want string }{
		{"internal/app/helper.go", `func helper(h comparisonHost){h.ShowCompared()}`, "for a command of its feature only"},
		{"internal/app/helper.go", `func helper(h comparisonHost){h.ShowConfigured(next,true)}`, "for a command of its feature only"},
		{"internal/app/helper.go", `func helper(h comparisonHost){h.ReadDetails(e)}`, "for a command of its feature only"},
		{"internal/app/helper.go", `func helper(h comparisonHost){show:=h.ShowCommit;show(c,v)}`, "for a command of its feature only"},
		{"internal/app/helper.go", `func leak(p *page)*savedPage{return p.compared};func helper(p *page){leak(p).CurrentPath=""}`, "is held outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){v:=[]*savedPage{p.compared};v[0].CurrentPath=""}`, "is held outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){v:=&p.compared.Parent;*v=0}`, "is held outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){v:=p.compared;v.CurrentPath=""}`, "is held outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){var v=(p.compared);v.CurrentPath=""}`, "is held outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){change(p.compared)}`, "is held outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.compared.Parent++}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){clear(p.compared.Folds)}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){delete(p.compared.Folds,"a")}`, "changes outside its owner"},
		{"internal/app/helper.go", `func helper(p *page){p.compared=nil}`, "changes outside its owner"},
		{"internal/app/page_visits.go", `func(a *App)applyVisit(p *page){p.compare=p.compare.WithoutVisit()}`, "changes outside its owner"},
		{host, `func(h comparisonHost)ShowCompared(){h.page.compared=nil}`, "changes outside its owner"},
		{host, `func(h comparisonHost)ShowCompared(){saved:=p.compared;use(saved)}`, ""},
		{host, `func(p *page)endVisit(){p.compare,p.compared=p.compare.WithoutVisit(),nil}`, ""},
		{"internal/app/restore.go", `func capturePage(p *page)savedPage{v:=*p.compared;return v}`, "is held outside its owner"},
		{"internal/app/compare_checkpoint.go", `func coveredPage(p *page)(savedPage,bool){v:=*p.compared;return v,true}`, ""},
	} {
		root := t.TempDir()
		writeSource(t, root, "base.go", "package fixture\n")
		writeFile(t, filepath.Join(root, tc.file), "package app\n"+tc.source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		got := slices.DeleteFunc(slices.Clone(r.Violations), func(v string) bool { return !strings.HasPrefix(v, "Page part") })
		if tc.want == "" && len(got) != 0 || tc.want != "" && !slices.ContainsFunc(got, func(v string) bool { return strings.Contains(v, tc.want) }) {
			t.Error(tc.source, got)
		}
	}
}
