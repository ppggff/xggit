package catalog

import (
	"testing"
	"xggit/internal/gitread"
)

func TestLabelsUseAliasAndTheShortestDistinguishingParent(t *testing.T) {
	repos := []*gitread.Repo{
		{Common: "/work/project/.git", Path: "/work/project"},
		{Common: "/archive/project/.git", Path: "/archive/project"},
		{Common: "/bare/one.git", Path: "/tmp/checkout"},
		nil,
	}
	input := func(i int) (*gitread.Repo, string, bool) { return repos[i], "", false }
	tabs := []int{0, 1, 2, 3}
	at := func(i int) int { return tabs[i] }
	got := Labels(len(tabs), at, input)
	if len(got) != 3 || got[0] != "project · work" || got[1] != "project · archive" || got[2] != "one.git" {
		t.Fatal(got)
	}
	if a := Labels(1, at, input); a[0] != "project" {
		t.Fatal(a)
	}
	if name := DisplayName(repos[2], "", true); name != "checkout" {
		t.Fatal(name)
	}
	if name := DisplayName(repos[2], "alias", true); name != "alias" {
		t.Fatal(name)
	}
	repos[1].Path = repos[0].Path
	repos[0].Endpoint.Host = "host"
	repos[1].Endpoint.Host = "host"
	repos[1].Endpoint.Port = 2222
	if remote := Labels(len(tabs), at, input); remote[0] == remote[1] || DisplayName(repos[0], "", true) != "project · host" {
		t.Fatal(remote)
	}
	repos[1].Endpoint = repos[0].Endpoint
	if same := Labels(len(tabs), at, input); same[0] != same[1] {
		t.Fatal(same)
	}
}

func TestLabelProjectionBorrowsOnlyTheRequestedRoster(t *testing.T) {
	empty := Labels[int](0, nil, nil)
	if empty == nil || len(empty) != 0 {
		t.Fatal(empty)
	}
	n := 0
	labels := Labels(1, func(i int) int {
		if i != 0 {
			t.Fatal(i)
		}
		return 7
	}, func(i int) (*gitread.Repo, string, bool) {
		n++
		if i != 7 {
			t.Fatal(i)
		}
		return &gitread.Repo{}, "chosen", false
	})
	if n != 1 || len(labels) != 1 || labels[7] != "chosen" {
		t.Fatal(n, labels)
	}
}
