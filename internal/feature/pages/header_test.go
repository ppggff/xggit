package pages

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/pageview"
)

func TestTabCaptionsDisambiguateFileHistoryWorkingScopeAndIncarnation(t *testing.T) {
	f := NewState("", "", pagekind.File).WithPath("prior/original.txt")
	if path, rev := f.TabFile(func() (string, string) { return "latest/name", "tip" }); path != "latest/name" || rev != "tip" {
		t.Fatal(path, rev)
	}
	if path, rev := f.TabFile(func() (string, string) { return "", "tag" }); path != f.CurrentPath() || rev != "tag" {
		t.Fatal(path, rev)
	}
	c := f.WithKind(pagekind.Compare)
	for _, old := range []string{"", "n", "o"} {
		p, r := c.WithComparison(gitread.Comparison{Old: old, New: "n"}).TabFile(nil)
		if old == "o" {
			if p != "" || r != "" {
				t.Fatal("pair used as file")
			}
		} else if p != f.CurrentPath() || r != "n" {
			t.Fatal(p, r)
		}
	}
	if shortPathHint("one/two/three") != "one/…/three" || shortPathHint("one/two") != "one/two" || shortPathHint("one") != "one" {
		t.Fatal("hint")
	}
	rows := []HeaderTab{
		{ID: "a", Title: "File · foo", Kind: pagekind.File, Name: "src/common/foo", Revision: "111", Top: true, Incarnation: 13},
		{ID: "b", Title: "File · foo", Kind: pagekind.File, Name: "src/common/foo", Revision: "222"},
		{ID: "c", Title: "File · foo", Kind: pagekind.File, Name: "lib/common/foo"},
		{ID: "d", Title: "Working", Kind: pagekind.Working, Scope: "all"},
		{ID: "e", Title: "Working", Kind: pagekind.Working, Scope: "all"},
		{ID: "f", Title: "Compare", Kind: pagekind.Compare, Notice: "note", Index: 5},
	}
	var commands []string
	button := func(label, icon, id string, args HeaderInput, disabled bool) pageview.Control {
		return pageview.Control{Key: id + args.Page + args.Mode, Label: label, Icon: icon, Disabled: disabled}
	}
	format := TabFormat{Short: func(v string) string { return v[:1] }, ScopeLabel: strings.ToUpper, Compared: func(i int) (gitread.Comparison, bool) { return gitread.Comparison{Old: "old", New: "new"}, i == 5 }, CloseReason: func(i, n int, mode string) string {
		if i == n-1 && mode == "right" {
			return "none"
		}
		return ""
	}}
	tabs := format.Tabs(rows, button, func(key, id string, raw json.RawMessage) {
		var args HeaderInput
		if err := json.Unmarshal(raw, &args); err != nil || key != strings.TrimPrefix(id, "page.")+":"+args.Page {
			t.Fatal(key, id, string(raw))
		}
		commands = append(commands, id+args.Page)
	})
	if len(commands) != 7 || commands[1] != "page.topa" || tabs[0].TopKey != "top:a" || tabs[1].TopKey != "" || tabs[0].Incarnation != 13 || tabs[5].Notice != "note" {
		t.Fatal(commands, tabs)
	}
	want := []string{"File · src/…/foo @ 1", "File · src/…/foo @ 2", "File · lib/…/foo", "Working · ALL", "Working · ALL (2)", "Compare"}
	for i, tab := range tabs {
		if tab.Title != want[i] {
			t.Errorf("tab %d got %q want %q", i, tab.Title, want[i])
		}
	}
	if tabs[0].Tooltip != "src/common/foo @ 111" || tabs[2].Tooltip != "lib/common/foo" || tabs[5].Tooltip != "old → new" || tabs[5].CloseMenu[0].Disabled || !tabs[5].CloseMenu[1].Disabled || tabs[5].CloseMenu[2].Key != "page.closefleft" {
		t.Fatal(tabs)
	}
	v := HeaderNavigation(pageview.HeaderValues{ActiveID: "a"}, 0, true, false, true, strings.ToUpper, button)
	if v.Back.Disabled || !v.Forward.Disabled || !v.Close.Disabled || v.Close.Key != "page.closea" || !v.Task.Disabled {
		t.Fatal(v)
	}
	params, _, _, _ := (feature.Definition{Parameters: []feature.Parameter{{Name: "repository"}, {Name: "page"}}}).TargetParameters()
	args := (HeaderInput{Page: "other"}).Addressed(params, "repo", "foreground")
	if args.Page != "other" || args.Repository != "repo" || args.Addressed(params, "new", "p") != args || (HeaderInput{}).Addressed(params, "repo", "p").Page != "p" || (HeaderInput{}).Addressed(feature.TargetPolicy{}, "repo", "p") != (HeaderInput{}) {
		t.Fatal(args)
	}
}

func TestHeaderTabIdentityUsesTheOriginalOrderedFields(t *testing.T) {
	tab := NewState("id", "title", pagekind.File).WithNotice("note").WithScope("scope").WithComparison(gitread.Comparison{Old: "a", New: "b"})
	expected := []any{"id", uint64(5), "title", "scope", "note", "a", "b"}
	got := tab.TabIdentity(5, "", "unused")
	if !reflect.DeepEqual(got, expected) {
		t.Fatal(got)
	}
	got[0] = "different"
	if file := tab.TabIdentity(5, "file", "revision"); !reflect.DeepEqual(file, append(expected, "file", "revision")) {
		t.Fatal(file)
	}
}
