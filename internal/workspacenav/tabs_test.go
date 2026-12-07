package workspacenav

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestTabsSnapshotAndCopyStayIndependent(t *testing.T) {
	input := []string{"main", "history", "todo"}
	live := Restore(input, 1)
	before := live
	input[1] = "changed"
	live.Snapshot()[1] = "changed"
	live.Select("todo")
	live.Replace(0, "linked main")
	live.Append("other")
	live.Reopen(1, "reopened")
	live.CloseAt(2, SelectPrevious)
	if !slices.Equal(before.Snapshot(), []string{"main", "history", "todo"}) || before.Index() != 1 || before.Current() != "history" {
		t.Fatal("changes escaped into prior snapshot", before)
	}
	if live.Select("closed") || live.Current() != "reopened" || !slices.Equal(live.Snapshot(), []string{"linked main", "reopened", "todo", "other"}) {
		t.Fatal("wrong selection or order after replacement/reopen", live)
	}
}

func TestCloseKeepsSelectionAndReleasesRemovedTabs(t *testing.T) {
	for _, tc := range []struct {
		active, close int
		policy        CloseSelection
		want          string
	}{
		{1, 1, SelectPrevious, "a"}, {1, 1, SelectNext, "c"},
		{2, 0, SelectNext, "c"}, {0, 1, SelectPrevious, "a"},
		{0, 0, SelectPrevious, "b"}, {2, 2, SelectNext, "b"},
	} {
		tabs := Of("a", "b", "c")
		tabs.SelectAt(tc.active)
		closed := tabs.At(tc.close)
		tabs.CloseAt(tc.close, tc.policy)
		if tabs.Current() != tc.want || slices.Contains(tabs.items[:cap(tabs.items)], closed) {
			t.Fatalf("close %+v left %v selected or retained the closed item", tc, tabs)
		}
	}
	tabs := Restore([]string{"only"}, 99)
	tabs.CloseAt(0, SelectNext)
	if tabs.Current() != "" || tabs.Index() != 0 || cap(tabs.items) != 0 {
		t.Fatal("last tab retained", tabs)
	}
}

func TestTabStorageIsPackagePrivate(t *testing.T) {
	cmd := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"), "test", "./testdata/private")
	output, err := cmd.CombinedOutput()
	if err == nil || !strings.Contains(string(output), "t.active undefined") || !strings.Contains(string(output), "t.items undefined") {
		t.Fatalf("external code must not be able to write either field: %v\n%s", err, output)
	}
}

func TestSelectionLifetime(t *testing.T) {
	tabs := Of("a", "b")
	first := tabs.Selection()
	plan := tabs
	plan.Select("b")
	tabs.Select("a")
	tabs.Install([]string{"b", "a", "other"}, 1)
	tabs.CloseAt(0, SelectNext)
	if first == 0 || tabs.Selection() != first {
		t.Fatal("planning or editing the background roster detached the current tab")
	}
	tabs.Select("other")
	tabs.Select("a")
	if tabs.Selection() == first {
		t.Fatal("round trip reused an old mount lifetime")
	}
	second := tabs.Selection()
	tabs.CloseAt(0, SelectNext)
	tabs.Reopen(0, "a")
	if tabs.Selection() == second || Restore(tabs.Snapshot(), 0).Selection() == tabs.Selection() {
		t.Fatal("reopen or restore reused a prior lifetime")
	}
}
