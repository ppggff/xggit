package sidebar

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestDisplayRowsKeepReferenceNamesAndDistinguishSiblings(t *testing.T) {
	text := func(key string) string { return "[" + key + "]" }
	for group, icon := range map[string]string{"BRANCHES": "branch", "REMOTE / me": "remote", "TAGS": "tag", "WORKTREES": "worktree", "收藏": "star", "最近": "recent", "STASHES": "stash", "other": "folder"} {
		if got := (Row{Header: true, Target: group}).Icon(); got != icon {
			t.Error(group, got)
		}
	}
	for _, tc := range []struct {
		row         Row
		icon, label string
	}{
		{Row{Label: "▾ REMOTE / origin", Header: true, Target: "REMOTE / origin"}, "remote", "[远程 / ]origin"},
		{Row{Label: "▸ TAGS", Folder: true, Kind: "tag"}, "folder", "标签"},
		{Row{Label: "▸ SUBMODULES · 工作区 HEAD", Header: true}, "folder", "[子模块 · 工作区 HEAD]"},
		{Row{Label: "other", Header: true}, "folder", "other"},
		{Row{Label: "✓ 隐藏 · HEAD · ★ topic", Kind: "branch"}, "branch", "topic"},
		{Row{Label: "work", Kind: "working"}, "working", "[work]"},
		{Row{Label: "module", Kind: "submodule"}, "worktree", "module"},
	} {
		if got := tc.row.DisplayLabel(text); got != tc.label || tc.row.Icon() != tc.icon {
			t.Error(tc, got, tc.row.Icon())
		}
	}
	ref := Row{Kind: "branch", Target: "refs/heads/topic"}
	tree := Row{Kind: "worktree", Path: "a/b/.."}
	if tree.Marker("a", "") != "当前" || tree.Marker("", "") != "" || tree.Marker("c", "") != "" || (Row{Kind: "worktree"}).Marker(".", "") != "" || ref.Marker("", "topic") != "HEAD" || ref.Marker("", "x") != "" || (Row{Kind: "branch", Target: "refs/heads/"}).Marker("", "") != "" {
		t.Error("marker")
	}
	if (Row{Kind: "tag", Path: "a", Target: "refs/heads/topic"}).Marker("a", "topic") != "" || (Row{Kind: "worktree", Path: "."}).Marker("", "") != "" {
		t.Error("unrelated marker")
	}
	if branchPrefixRunes("abc", "abc", 1) != 1 || branchPrefixRunes("a�", "a", 2) != 1 {
		t.Error("prefix bounds")
	}
	a := "项目/🙂Alpha"
	b := "项目/🙂Beta"
	tail := strings.Repeat("x", 21)
	row := func(name string) Row { return Row{Kind: "branch", Target: "refs/heads/" + name, Label: name} }
	rows := []Row{row(a + tail), row(b + tail), row("tiny"), row("elsewhere/deeper/name" + tail), {Header: true, Kind: "branch", Label: a + tail}, {Folder: true, Kind: "branch", Label: a + tail}, {Kind: "worktree", Label: a + tail}}
	pos := utf8.RuneCountInString("项目/🙂") + 1
	if got := BranchLabelFocus(rows, ""); !reflect.DeepEqual(got, map[int]int{0: pos, 1: pos}) {
		t.Error(got)
	}
	if got := BranchLabelFocus(rows, " aLPHA "); !reflect.DeepEqual(got, map[int]int{0: pos}) {
		t.Error(got)
	}
	duplicates := []Row{row(a + tail), row(a + tail), row("长长长长长长长"), row("中中中中中中中")}
	if got := BranchLabelFocus(duplicates, ""); len(got) != 0 {
		t.Error(got)
	}
	peers := []Row{row(a + tail), row(b + tail), row("项目/🙂extraMatch" + tail)}
	for _, name := range []string{a, b} {
		part := row(name + tail)
		part.Folder = true
		peers = append(peers, part)
		part.Folder, part.Header = false, true
		peers = append(peers, part)
	}
	if got := BranchLabelFocus(peers, "Match"); len(got) != 3 || got[0] != pos || got[1] != pos || got[2] != pos+5 {
		t.Error(got)
	}
	if got := BranchLabelFocus([]Row{row("tiny")}, "ny"); got[0] != 3 {
		t.Error(got)
	}
}
