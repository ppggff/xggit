package navigator

import (
	"strings"
	"testing"
	"xggit/internal/gitread"
)

func TestNavigatorRowIdentityAndCommandObservation(t *testing.T) {
	oid := strings.Repeat("a", 40)
	short := func(s string) string { return s[:min(7, len(s))] }
	co := item{Kind: "commit", ID: "co", Target: oid, Title: short(oid) + " message", Detail: "repo · tree · " + oid + " · writer", Owner: 1, Star: true, Recent: true, Current: true}
	n := panel{context: 1, focus: true, focusSerial: 3, total: 52, results: []Match[int, int]{{Item: co}}}.WithOpen(true)
	n.category = "仓库"
	v := n.PanelView(PanelBinding{Scene: "frame", Token: "token", NoHover: true}, original, func(int) (string, string) { return "repo", "tree" })
	if v.FocusSerial != 3 || len(v.Categories) != len(Categories()) || v.Scene != "frame" || !v.NoRowHover || v.ContextTip != "tree" || !strings.Contains(v.Count, "52") {
		t.Fatal(v)
	}
	v = panel{}.PanelView(PanelBinding{}, original, nil)
	if v.ContextTip == "" || v.Context != v.ContextTip || len(PanelLabels()) == 0 {
		t.Fatal(v.Context)
	}
	row := n.Match(0).View("仓库", "", "key", "subtitle", original, short, nil)
	if row.Lead != 7 || row.Mark != "★ 当前" || row.Key != "key" || !strings.Contains(row.Description, oid) || strings.Contains(row.Summary, oid) || !row.Recent || co.ReferenceMenu() || !(item{Kind: "tag"}).ReferenceMenu() {
		t.Fatal(row)
	}
	b := CandidateVersion{Run: "run", Owner: "one", References: "ref"}
	key := co.Identity(b, nil, nil)
	b.Replay = true
	b.CancelPage = true
	replay := co.Identity(b, func() string { return "undo" }, nil)
	b.Replay = false
	cancel := co.Identity(b, nil, func() string { return "cancel" })
	if key == replay || key == cancel || cancel == replay {
		t.Fatal("operation identity")
	}
	token := n.Token("run", 1, 3, func(item) string { return key })
	if token == n.Token("run", 1, 3, func(item) string { return replay }) || token == n.Token("run", 2, 3, func(item) string { return key }) {
		t.Fatal("stale projection")
	}
	state := Observe(n, token, func(v item) string { return v.ID })
	if !state.Open || state.Token != token || len(state.Candidates) != 1 || state.Candidates[0].Activation != co.ID || state.Total != 52 || !state.FocusRequested {
		t.Fatal(state)
	}
	if out := Observe[int, int, string](n.WithOpen(false), token, nil); out.Open || out.Candidates == nil || len(out.Candidates) != 0 {
		t.Fatal(out)
	}
}
func TestNavigatorSubtitleIncludesOnlyDisambiguatingFields(t *testing.T) {
	src := SubtitleSource[int, int]{Repository: func(int) string { return "repo · tree" }, Worktrees: func(int) []gitread.Worktree { return []gitread.Worktree{{Path: "path", Branch: "main", Head: "A"}} },
		Refs: func(int) []gitread.Ref { return []gitread.Ref{{Name: "ref", OID: "X"}} }, Visibility: func(_ int, name string) (bool, bool, bool) { return name == "ref", true, false },
		Page: func(int) (string, string, string, string) { return "", "file", "", "commit" }, Text: original, Short: original}
	for _, tc := range []struct {
		v    item
		part string
	}{
		{item{Kind: "repo", Target: "location"}, "location"},
		{item{Kind: "worktree", Owner: 1, Target: "path"}, "main @ A · path"},
		{item{Kind: "commit", Owner: 1, Target: "X", Detail: "repo · tree · X · writer"}, "repo · tree · writer"},
		{item{Kind: "branch", Owner: 1, Target: "ref"}, "X · 已隐藏"},
		{item{Kind: "tag", Owner: 1, Target: "other"}, "范围外"},
		{item{Kind: "page", Page: 2}, "file · commit"},
		{item{Kind: "blame", Disabled: "off", Path: "p", Target: "rev"}, "off · p · rev"},
	} {
		if got := tc.v.Subtitle(2, src); !strings.Contains(got, tc.part) {
			t.Fatal(tc.v, got)
		}
	}
}
