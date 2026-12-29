package navigator

import (
	"testing"
	"xggit/internal/pagekind"
)

func TestNavigatorInputStartsFromCurrentQuery(t *testing.T) {
	v := map[string]string{"projectionToken": "older"}
	InputDefaults(v, "current", "")
	if v["query"] != "current" || v["projectionToken"] != "" || v["category"] != CategoryID("") {
		t.Fatal(v)
	}
}

func TestRecentLabelShowsStoredTargetVersion(t *testing.T) {
	title := func(kind pagekind.Kind, label string) string {
		if kind != pagekind.File {
			t.Fatal(kind)
		}
		return label
	}
	same := func(s string) string { return s }
	v := Record{Kind: "page", PageKind: pagekind.File, Label: "name", Target: "old"}
	label := func() string { return RecentLabel(Records([]Record{v}), RecordID(v), title, same, same) }
	if label() != "name · old" {
		t.Fatal(label())
	}
	v.TargetVersion = 1
	if label() != "name" {
		t.Fatal(label())
	}
	v.PageTarget = &PageTarget{Revision: "new", Regexp: true}
	if label() != "name · new · 正则表达式" {
		t.Fatal(label())
	}
	other := v
	other.Path = "unrelated"
	other.Label = "other"
	if got := RecentLabel(Records([]Record{{Kind: "commit"}, other, v}), RecordID(v), title, same, same); got != "name · new · 正则表达式" {
		t.Fatal("unrelated label", got)
	}
	if RecentLabel(Recents{}, "missing", nil, nil, nil) != "missing" {
		t.Fatal("unknown recent")
	}
}
