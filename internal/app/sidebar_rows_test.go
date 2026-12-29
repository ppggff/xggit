package app

import (
	"fmt"
	"slices"
	"testing"
	"xggit/internal/feature/sidebar"
	"xggit/internal/gitread"
)

func TestSidebarNestedGroupsKeepLabelsAndOrder(t *testing.T) {
	a, s := sidebarScaleFixture(1)
	p := s.current()
	p.sidebar = p.sidebar.WithCollapsed(map[string]bool{"REMOTE / origin": false, "REMOTE / next": false, "dir:BRANCHES:组": true})
	p.sidebar = p.sidebar.WithSort("文件夹优先 · 名称")
	p.timeline = p.timeline.WithIncluded(map[string]bool{"refs/heads/a": true, "refs/remotes/origin/dev": true})
	p.timeline = p.timeline.WithHidden(map[string]bool{"refs/heads/组/工具/fix": true})
	s.refs = []gitread.Ref{
		{Kind: "branch", Name: "refs/heads/a"},
		{Kind: "branch", Name: "refs/heads/组/工具/fix"},
		{Kind: "branch", Name: "refs/heads/组/topic"},
		{Kind: "remote", Name: "refs/remotes/origin/dev"},
		{Kind: "remote", Name: "refs/remotes/next/dev"},
		{Kind: "tag", Name: "refs/tags/v1"},
		{Kind: "remote", Name: "refs/remotes/next/topic/test"},
	}
	labels := func() []string {
		var v []string
		for _, row := range a.sideRows(s) {
			if row.Kind != "working" {
				v = append(v, row.Label)
			}
		}
		return v
	}
	collapsed := []string{"▾ BRANCHES  3", "▸ 组", "✓ a", "▾ REMOTE / next  2", "▾ topic", "test", "dev", "▾ REMOTE / origin  1", "✓ dev", "▾ TAGS  1", "v1"}
	if got := labels(); !slices.Equal(got, collapsed) {
		t.Fatal(got)
	}
	p.sidebar = p.sidebar.WithClosed("dir:BRANCHES:组", false)
	want := append([]string{collapsed[0], "▾ 组", "▾ 工具", "隐藏 · fix", "topic"}, collapsed[2:]...)
	if got := labels(); !slices.Equal(got, want) {
		t.Fatal(got)
	}
	p.sidebar = p.sidebar.WithFilter("fix")
	p.sidebar = p.sidebar.WithFilterCollapsed(map[string]bool{"dir:BRANCHES:组/工具": true})
	if got := labels(); !slices.Equal(got, []string{"▾ BRANCHES  1", "▾ 组", "▸ 工具"}) {
		t.Fatal(got)
	}
	p.sidebar = p.sidebar.WithFilter("")
	if got := labels(); !slices.Equal(got, want) {
		t.Fatal("filter changed unfiltered expansion", got)
	}
}

func TestSidebarDuplicateReferenceAndSiblingOrder(t *testing.T) {
	a, s := sidebarScaleFixture(1)
	p := s.current()
	p.sidebar = p.sidebar.WithCollapsed(map[string]bool{})
	p.sidebar = p.sidebar.WithSort("最近提交")
	s.refs = []gitread.Ref{
		{Kind: "branch", Name: "refs/heads/topic/nested", Time: 40},
		{Kind: "branch", Name: "refs/heads/z", Time: 30},
		{Kind: "branch", Name: "refs/heads/a", Time: 20},
		{Kind: "branch", Name: "refs/heads/z", Time: 10},
	}
	var names []string
	for _, row := range a.sideRows(s) {
		if row.Group == "BRANCHES" {
			names = append(names, row.Label)
		}
	}
	if !slices.Equal(names, []string{"▾ topic", "nested", "z", "a"}) {
		t.Fatal(names)
	}
}

func sidebarRebuildFixture(shape string) (*App, *session) {
	a, s := sidebarScaleFixture(1)
	p := s.current()
	p.sidebar = p.sidebar.WithCollapsed(map[string]bool{"REMOTE / origin": false})
	if shape == "closed" {
		p.sidebar = p.sidebar.WithCollapsed(nil)
	}
	if shape == "flat" || shape == "closed" {
		return a, s
	}
	if shape == "tags" {
		s.refs = s.refs[:0]
		for i := range 8000 {
			s.refs = append(s.refs, gitread.Ref{Name: fmt.Sprintf("refs/tags/v%04d", i), Kind: "tag"})
		}
		return a, s
	}
	if shape == "dirs" {
		p.sidebar = p.sidebar.WithSort("文件夹优先 · 名称")
	}
	s.refs = nil
	for i := range 4000 {
		name := fmt.Sprintf("refs/heads/dev-%04d", i)
		if i%5 != 0 {
			name = fmt.Sprintf("refs/heads/team-%d/release-%d/issue-%d", i%80, i%400, i)
		}
		if shape == "deep" {
			name = fmt.Sprintf("refs/heads/team/%d/cat/grow/subgroup/%d/more/content/issue-%d", i%8, i%64, i)
		}
		s.refs = append(s.refs, gitread.Ref{Name: name, Kind: "branch"})
		if shape == "folded" {
			p.sidebar = p.sidebar.WithClosed("dir:BRANCHES:"+fmt.Sprintf("team-%d", i%80), true)
		}
	}
	return a, s
}

// Rebuild the visible rows while allowing reference order reuse.
func BenchmarkSidebarRebuild(b *testing.B) {
	for _, shape := range []string{"closed", "flat", "tags", "tree", "dirs", "folded", "deep"} {
		b.Run(shape, func(b *testing.B) {
			a, s := sidebarRebuildFixture(shape)
			p := s.current()
			want := a.cachedSidebarRows(s, nil).List().Len()
			if want < 2 {
				b.Fatal("missing rows", want)
			}
			b.ReportAllocs()
			for b.Loop() {
				p.sidebarRowsProjection = sidebar.Projection{}
				if n := a.cachedSidebarRows(s, nil).List().Len(); n != want {
					b.Fatal(n)
				}
			}
		})
	}
}

func (a *App) sideRows(s *session) []sideRow { rows, _ := a.sidebarRowsSnapshot(s); return rows }
