package catalog

import (
	"slices"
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
	got := Labels(slices.All(tabs), len(tabs), input)
	if len(got) != 3 || got[0] != "project · work" || got[1] != "project · archive" || got[2] != "one.git" {
		t.Fatal(got)
	}
	if a := Labels(slices.All(tabs[:1]), 1, input); a[0] != "project" {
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
	if remote := Labels(slices.All(tabs), len(tabs), input); remote[0] == remote[1] || DisplayName(repos[0], "", true) != "project · host" {
		t.Fatal(remote)
	}
	repos[1].Endpoint = repos[0].Endpoint
	if same := Labels(slices.All(tabs), len(tabs), input); same[0] != same[1] {
		t.Fatal(same)
	}
}
