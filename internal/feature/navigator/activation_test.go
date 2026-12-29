package navigator

import (
	"strings"
	"testing"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

func TestNavigatorCandidateBindsOnlyExistingDestinations(t *testing.T) {
	known := func(id string) bool { return id == "existing" }
	current := func(owner int) int { return owner + 10 }
	refs := func(int) []gitread.Ref {
		return []gitread.Ref{{Kind: "tag", Name: "blob", TargetType: "blob", ObjectOID: "raw"}, {Name: "head", OID: "resolved"}}
	}
	for alias, want := range legacy {
		id, target := (item{Kind: "command", Command: want}).ResolveCommand(known, nil, nil)
		if id != alias || target.Owner != 0 || target.Destination != 0 {
			t.Fatal(alias, want, id)
		}
	}
	for _, tc := range []struct {
		v           item
		want        string
		owner, page int
	}{
		{item{Kind: "command", Command: "existing"}, "existing", 0, 0},
		{item{Kind: "command", Command: "search-code", Target: "word"}, "code.search", 0, 0},
		{item{Kind: "command", Command: "search-history", Target: "word"}, "history.search", 0, 0},
		{item{Kind: "command", Command: "unknown"}, "", 0, 0},
		{item{Kind: "repo", Target: "path"}, "repo.open", 0, 0}, {item{Kind: "repo", Owner: 2}, "repo.activate", 2, 0},
		{item{Kind: "page", Page: 7}, "page.activate", 0, 7}, {item{Kind: "page", Page: 7, RecentID: "saved"}, "navigation.recent.open", 0, 0},
		{item{Kind: "worktree", Target: "path"}, "worktree.activate", 0, 0}, {item{Kind: "version-files", Common: "repo", Target: "oid"}, "navigation.files.open", 0, 0},
		{item{Kind: "tag", Owner: 2, Target: "blob"}, "tag.open", 2, 12}, {item{Kind: "branch", Owner: 3, Target: "head"}, "history.locate", 3, 13},
		{item{Kind: "commit", Target: "oid"}, "history.locate", 0, 0}, {item{Kind: "file", Path: "p"}, "file.history", 0, 0},
		{item{Kind: "blame", Path: "p"}, "file.blame", 0, 0}, {item{Kind: "unknown"}, "", 0, 0},
	} {
		id, target := tc.v.ResolveCommand(known, current, refs)
		if id != tc.want || target.Owner != tc.owner || target.Destination != tc.page || target.Stored != (tc.v.Kind == "version-files") || target.Input.Page != "" || target.Input.Repository != "" {
			t.Fatal(tc, id, target)
		}
		if tc.v.Kind == "tag" && target.Input.Revision != "raw" || tc.v.Kind == "branch" && target.Input.Revision != "resolved" {
			t.Fatal("object identity", target)
		}
		if strings.HasPrefix(tc.v.Command, "search-") && (target.Input.Query == nil || *target.Input.Query != "word") {
			t.Fatal("lost query")
		}
		if tc.v.ActionHint(original, refs) == "" {
			t.Fatal(tc)
		}
		want := tc.v.Kind != "command" && id != "history.locate" && id != "tag.open"
		if (tc.v.ActivationCandidate(id) != nil) != want {
			t.Fatal(id, want)
		}
	}
	if got := (item{Disabled: "reason"}).ActionHint(original, nil); got != "reason" {
		t.Fatal(got)
	}
	if got := (item{Kind: "tag", Owner: 1, Target: "head"}).ActionHint(original, refs); !strings.Contains(got, "定位提交") {
		t.Fatal(got)
	}
	if (item{Owner: 4}).PageOwner(7, nil) != 4 || (item{}).PageOwner(7, nil) != 7 || (item{}).PageOwner(0, func() int { return 9 }) != 9 {
		t.Fatal("page binding priority")
	}
	for _, tc := range []struct {
		v     item
		p     FormPolicy
		panel bool
	}{
		{item{Kind: "page"}, FormPolicy{User: true}, false}, {item{Kind: "command"}, FormPolicy{User: true}, true},
		{item{Kind: "command"}, FormPolicy{Known: true, Preview: true, Direct: true}, true},
		{item{Kind: "command"}, FormPolicy{Known: true, NeedsForm: true}, true},
		{item{Kind: "command"}, FormPolicy{Known: true, NeedsForm: true, Direct: true}, false},
		{item{Kind: "command", Command: "search-code"}, FormPolicy{Known: true, NeedsForm: true}, false},
	} {
		id, args := tc.v.Activation("candidate", feature.Destination{Path: "path"}, func(string) FormPolicy { return tc.p })
		if (id == "commands.open") != tc.panel || tc.panel && args.Target != "candidate" || !tc.panel && args.Path != "path" {
			t.Fatal(id, args)
		}
	}
}
