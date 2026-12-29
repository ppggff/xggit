package preferencefile

import (
	"encoding/json"
	"math"
	"testing"
)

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
