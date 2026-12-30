package preferencefile

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"xggit/internal/preferences"
	"xggit/internal/typeface"
)

func TestSettingsGroupsLeaveOtherRecordsAlone(t *testing.T) {
	type file = File[int, string, int, []string]
	original := file{Sidebar: 311, History: 290, Files: 27, SidebarHidden: true, ActiveRepo: "active", RecentRepos: []string{"old"}, OpenSessions: []string{"first"}, Searches: map[string][]int{"test": {1}}, NavigatorRecent: []string{"mark"}}
	v := preferences.Defaults()
	v.Font, v.Theme, v.InterfaceZoom = "code", "dark", 110
	v.Typefaces = typeface.Set{"diff": {Family: "code", Size: 16}}
	v.GitExecutable = "/fixture/git"
	v.ListHoverDisabled = []string{"history"}
	for _, o := range preferences.ConnectionSwitches(&v.OptIns) {
		*o.Value = true
	}
	// Every group must be copied in both directions. The shared file may
	// contain other records between the groups, never two copies of a key.
	f := original.WithValues(v)
	if !reflect.DeepEqual(f.Values(), v) || !reflect.DeepEqual(f.WithValues(preferences.Values{}), original) {
		t.Fatal("incomplete or destructive settings projection")
	}
	raw, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	var back file
	if err := json.Unmarshal(raw, &back); err != nil || !reflect.DeepEqual(f, back) {
		t.Fatal("lost fields after encoding", err, string(raw))
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatal(err)
	}
	for _, o := range preferences.ConnectionSwitches(&v.OptIns) {
		if string(keys[o.Field]) != "true" {
			t.Fatal("missing flat setting", o.Field)
		}
	}
}

func TestSeparateWorkspaceKeepsOnlyTheInMemorySessionMirror(t *testing.T) {
	p := File[int, string, int, []string]{OpenSessions: []string{"one"}, ActiveRepo: "repo", Searches: map[string][]int{"p": {2, 3}}, RepositoryBrowserHistory: []int{7}, NavigatorRecent: []string{"last"}}
	for _, separate := range []bool{true, false} {
		data, err := p.Encode(separate)
		if err != nil {
			t.Fatal(err)
		}
		var got File[int, string, int, []string]
		if err = json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		if separate != (got.OpenSessions == nil) || separate != (got.ActiveRepo == "") || got.Searches["p"][0] != 2 || got.RepositoryBrowserHistory[0] != 7 || got.NavigatorRecent[0] != "last" {
			t.Fatal(got)
		}
	}
	if p.ActiveRepo != "repo" || p.OpenSessions[0] != "one" {
		t.Fatal("mutated mirror")
	}
	p.FontSize = float32(math.NaN())
	if _, err := p.Encode(true); err == nil {
		t.Fatal("invalid preference")
	}
}

func TestDroppingTheSessionMirrorMatchesSeparateWorkspaceEncoding(t *testing.T) {
	p := File[int, string, int, []string]{OpenSessions: []string{"old"}, ActiveRepo: "repo", RecentRepos: []string{"repo"}, Searches: map[string][]int{"repo": {3}}}
	v := p.WithoutLegacySessions()
	if v.OpenSessions != nil || v.ActiveRepo != "" || len(p.OpenSessions) != 1 || p.ActiveRepo != "repo" || v.RecentRepos[0] != "repo" || v.Searches["repo"][0] != 3 {
		t.Fatal(p, v)
	}
	separate, err := p.Encode(true)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := v.Encode(false)
	if err != nil || string(separate) != string(raw) {
		t.Fatal(err, string(separate), string(raw))
	}
}
