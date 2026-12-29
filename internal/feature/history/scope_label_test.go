package history

import (
	"strings"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/refname"
)

func TestScopeLabelsKeepFixedTargetsAndReferenceOrder(t *testing.T) {
	text := func(s string) string { return s }
	s := (State{}).WithReferenceMode("selected").WithIncluded(map[string]bool{"refs/heads/main": true}).WithHidden(map[string]bool{"refs/heads/old": true})
	title, tip := s.DescribeScope(pagekind.History, text, nil)
	if title != refname.Label("refs/heads/main")+" · 隐藏 1" || !strings.HasPrefix(tip, "显示："+refname.Label("refs/heads/main")+"\n隐藏："+refname.Label("refs/heads/old")+"\n") {
		t.Fatal(title, tip)
	}
	if title, _ := s.WithReferenceMode("all").WithHidden(nil).DescribeScope(pagekind.History, text, nil); title != "全部引用" {
		t.Fatal(title)
	}
	page := FixedScope{Repository: "/repo", Revision: "revision", RawTag: true, Tag: func() string { return "object" }, Working: func() string { return "staged" }, Comparison: func() string { return "new" }}
	fixed := func() FixedScope { return page }
	_, tip = s.WithQuery(gitread.Query{Tips: []string{"single"}, Path: "file"}).DescribeScope(pagekind.File, text, fixed)
	if !strings.HasPrefix(tip, "/repo\nsingle\nfile\n") {
		t.Fatal(tip)
	}
	s = State{}
	if label, _ := s.DescribeScope(pagekind.Tag, text, fixed); label != "object" {
		t.Fatal(label)
	}
	if label, _ := s.DescribeScope(pagekind.Working, text, fixed); label != "未提交 · staged" {
		t.Fatal(label)
	}
	page.Revision = ""
	if label, tip := s.WithQuery(gitread.Query{Exact: []string{"one", "two"}}).DescribeScope(pagekind.Tag, text, fixed); label != "精确提交集 · 2" || !strings.HasPrefix(tip, "/repo\nnew\n") {
		t.Fatal(label, tip)
	}
}
