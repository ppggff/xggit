package history

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/historyorder"
	"xggit/internal/historyread"
	"xggit/internal/historyview"
	"xggit/internal/navigationview"
	"xggit/internal/pagekind"
	"xggit/internal/refname"
)

// Capture values only. No page, executor, Git process or native render loop
// is needed to check how the presentation describes a command.
func toolbarProbe() (Controls, map[string]MenuInput) {
	seen := map[string]MenuInput{}
	return Controls{
		Text: func(s string) string { return s },
		Register: func(label, id string, input MenuInput, disabled, checked bool) navigationview.MenuItem {
			key := id + "/" + strconv.Itoa(len(seen))
			seen[key] = input
			return navigationview.MenuItem{Key: key, Label: label, Disabled: disabled, Checked: checked}
		},
	}, seen
}
func probeField(name, value, label, placeholder string) historyview.Field {
	return historyview.Field{Key: name, Lifetime: "frame", Value: value, Label: label, Placeholder: placeholder}
}
func TestHistoryOrderMenuMatchesFormAndCommand(t *testing.T) {
	choices := historyorder.Choices()
	var values []string
	for _, cmd := range Feature().Commands {
		if d := cmd.Definition(); d.ID == "history.order" {
			values = d.Parameters[0].Enum
		}
	}
	if !slices.Equal(values, historyorder.Values()) {
		t.Fatal("history.order schema", values)
	}
	for _, id := range append(slices.Clone(values), "") {
		c, seen := toolbarProbe()
		s := linear().WithQuery(gitread.Query{Order: id})
		v := historyview.Values{}
		c.SearchCommands(&v, s, MenuStatus{})
		if len(v.More) <= len(choices) || !v.More[len(choices)].Separator {
			t.Fatal("missing history orders", v.More)
		}
		if id == "" {
			id = historyorder.Default
		}
		for i, order := range choices {
			item := v.More[i]
			if !strings.HasPrefix(item.Key, "history.order/") || seen[item.Key].Sort != order.Value ||
				item.Label != order.Label || item.Checked != (order.Value == id) || OrderDefault(s) != id {
				t.Fatal(id, item, seen[item.Key].Sort, OrderDefault(s))
			}
		}
	}
}

func TestHistoryCommandsRegisterOnlyOfferedActions(t *testing.T) {
	c, seen := toolbarProbe()
	c.EditBlocked = EditBlocked(false, FilterStatus{})
	if !c.EditBlocked || EditBlocked(true, FilterStatus{}) || EditBlocked(false, FilterStatus{Editable: true}) {
		t.Fatal("editing while busy")
	}
	for _, kind := range []string{"提交", "提交 ID / 引用", "版本代码"} {
		s := linear().WithDraft(historyread.NewDraft().WithKind(kind)).WithConditionFocus("text")
		v := historyview.Values{LocateMode: kind == "提交 ID / 引用"}
		c.Toolbar(&v, s, ToolbarSource{HashLength: 8, RecordFilter: "needle"}, probeField, func() string { return tip }, func(string) string { return "short" })
		c.SearchCommands(&v, s, MenuStatus{Selected: true})
		if v.FocusField != "query" || v.HashWidth != 80 || v.RecordFilter.Value != "needle" || !v.AddFilter.Disabled || !v.Search.Disabled || len(v.ResultMenu) != 6 || v.ResultMenu[0].Disabled {
			t.Fatal(kind, v.FocusField, v.HashWidth, v.AddFilter, v.Search, len(v.ResultMenu))
		}
		if (kind == "版本代码") != (v.CodeRevision == "short") || v.LocateMode != v.FindInputDisabled || (kind == "提交") != strings.HasPrefix(v.ClearQuery.Key, "history.search/") {
			t.Fatal(kind, v.CodeRevision, v.FindInputDisabled, v.ClearQuery.Key)
		}
		if v.LocateMode && len(v.Kinds) != 9 || !v.LocateMode && len(v.Kinds) != 11 {
			t.Fatal(v.Kinds)
		}
	}
	co := gitread.Commit{OID: mid, SummaryOnly: true, Shallow: true}
	row, person := c.RowMenus(MenuStatus{}, co, []refname.Badge{{Label: "main", Target: "head"}}, func(b refname.Badge) []navigationview.MenuItem { return []navigationview.MenuItem{{Key: b.Key()}} })
	if len(row) == 0 || !person[0].Disabled || person[1].Disabled || seen[person[1].Key].Target != mid || seen[person[1].Key].Query != nil {
		t.Fatal("deferred identity request")
	}
	artifacts := 0
	for _, item := range row {
		if strings.HasPrefix(item.Key, "artifact.open/") {
			artifacts++
			if !item.Disabled {
				t.Fatal("missing parent allowed")
			}
		}
	}
	if artifacts != 2 {
		t.Fatal(artifacts)
	}
	id := c.identityMenu(gitread.Commit{Author: "Dev"}, "author", true)
	if id[0].Disabled || *seen[id[0].Key].Query != "Dev" || !id[4].Disabled {
		t.Fatal(id)
	}
	if got := c.ResultMenu(MenuStatus{Busy: true, Selected: true}); !got[0].Disabled || !got[2].Disabled || !got[3].Disabled {
		t.Fatal(got)
	}
}

func TestHistoryConditionsRecordsAndBadgeProjection(t *testing.T) {
	c, seen := toolbarProbe()
	s := linear().WithQuery(gitread.Query{Kind: "提交", Text: "x", Path: "file"}).WithDraft(historyread.NewDraft().WithText("x").WithFilter(gitread.HistoryFilter{Since: "date"})).WithReferenceMode("selected").WithIncluded(map[string]bool{"refs/heads/main": true})
	v := historyview.Values{Query: historyview.Field{Value: "x"}}
	c.Conditions(&v, s, pagekind.History, "query", func(target string) []navigationview.MenuItem { return []navigationview.MenuItem{{Key: target}} })
	if len(v.ClearFields) != 2 || len(v.Conditions) != 2 || !v.Conditions[0].Applied || !v.Conditions[1].IsPath || len(v.ScopeMenu) != 1 || v.ScopeMenu[0].Children[1].Key != "refs/heads/main" || v.ClearConditions.Key == "" {
		t.Fatal(len(v.ClearFields), v.Conditions, v.ScopeMenu)
	}
	c.Records(&v, []RecentSearch{{ID: "ignored"}, {ID: "second", Label: "item"}, {ID: "first", Detail: "an ITEM", Starred: true}}, "ItEm")
	if len(v.RecordsList) != 2 || v.RecordsList[0].Key != "first" || v.RecordsList[1].Key != "second" || seen[v.RecordsList[0].Star.Key].Mode != "unstar" || seen[v.RecordsList[1].Star.Key].Mode != "star" || !strings.HasSuffix(v.RecordsClear.Label, "(2)") {
		t.Fatal(v.RecordsList, v.RecordsClear)
	}
	var styles []string
	badges := BadgeValues([]refname.Badge{{Kind: "tag", Label: "v"}, {Kind: "branch", Upstream: "origin/main"}}, c.Text, func(kind string) historyview.Badge { styles = append(styles, kind); return historyview.Badge{} })
	if len(badges) != 2 || badges[0].Icon != "tag" || badges[1].Icon != "" || !strings.Contains(badges[1].Tooltip, "origin/main") || !slices.Equal(styles, []string{"tag", "tracking"}) {
		t.Fatal(badges, styles)
	}
}
