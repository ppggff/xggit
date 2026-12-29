package history

import (
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/historyview"
)

func TestHistoryEventInputsAndSameReportFilter(t *testing.T) {
	meta := historyview.Values{FocusField: "query", FocusSerial: 2, Kind: "commit"}
	meta.Query.Key, meta.RecordFilter.Key, meta.Search.Key = "q", "record", "apply"
	if !RecognizesInput(&meta, "q") || !RecognizesInput(&meta, "record") || RecognizesInput(&meta, "outside") {
		t.Fatal("unrecognized field")
	}
	if !ConfirmedFocus(&meta, 2, 2, "text") || ConfirmedFocus(&meta, 2, 2, "query") || ConfirmedFocus(&meta, 0, 0, "text") || ConfirmedFocus(&meta, 2, 3, "text") || ConfirmedFocus(&meta, 1, 1, "text") {
		t.Fatal("focus acknowledgement")
	}
	action := NativeAction{Kind: historyview.Edit, Name: "path", Source: "button", Value: "src"}
	plan, err := action.Interpret(&meta, nil, nil)
	if err != nil || !plan.Continue || !plan.EditsFilter || plan.Input.Target != "path" || *plan.Input.Query != "src" || plan.ID != "search.input" {
		t.Fatal(plan, err)
	}
	draft := historyread.NewDraft().WithFilter(gitread.HistoryFilter{Path: "src", Since: "yesterday", Until: "today"})
	action = NativeAction{Key: "add"}
	if args, skip := action.RegisteredInput("history.filter.add", &meta, draft, plan.EditsFilter); skip || args == nil || args.Path != "src" || args.Since != "yesterday" || args.Until != "today" || args.Page != "" || args.Repository != "" {
		t.Fatal(args, skip)
	}
	if args, skip := action.RegisteredInput("history.filter.add", &meta, draft, false); skip || args != nil {
		t.Fatal("overrode another frame")
	}
	if _, skip := action.RegisteredInput("history.search", &meta, draft, false); skip {
		t.Fatal("unrelated control")
	}
	action.Key = "apply"
	if _, skip := action.RegisteredInput("history.search", &meta, draft, false); !skip {
		t.Fatal("empty search")
	}
	draft = draft.WithText("test")
	if _, skip := action.RegisteredInput("history.search", &meta, draft, false); skip {
		t.Fatal("nonempty search")
	}
	if _, skip := action.RegisteredInput("history.search", &meta, draft.WithKind(gitread.ExpressionKind), false); !skip {
		t.Fatal("expression field")
	}
	meta.Kind = "ref"
	if _, skip := action.RegisteredInput("history.search", &meta, historyread.NewDraft(), false); skip {
		t.Fatal("reference picker")
	}
}

func TestHistoryEventCommandsOnlyUseDisplayedRows(t *testing.T) {
	model := historyview.New(historyview.Values{}, []historyview.Row{{OID: "shown"}}, historyview.Style{}, nil, nil)
	meta := historyview.Values{Projection: "rows"}
	type action = NativeAction
	cases := []struct {
		a  action
		id string
	}{
		{action{Kind: historyview.Edit, Name: "query", Value: "search"}, "search.input"},
		{action{Kind: historyview.Edit, Name: "search-records"}, "search.input"},
		{action{Kind: historyview.Edit, Name: "kind", Value: "ref"}, "search.input"},
		{action{Kind: historyview.Edit, Name: "unknown"}, ""},
		{action{Kind: historyview.Copy, Target: "shown", Name: "hash"}, "clipboard.copy"},
		{action{Kind: historyview.Copy, Target: "shown", Name: "subject"}, ""},
		{action{Kind: historyview.Copy, Target: "other", Name: "hash"}, ""},
		{action{Kind: historyview.Fold, Target: "shown", Enabled: true}, "history.fold"},
		{action{Kind: historyview.Fold, Target: "other"}, ""},
		{action{Kind: historyview.RecordsPanel, Enabled: true}, "layout.panel"},
		{action{Kind: historyview.Button, Key: "history-submit", Target: "shown"}, "search.open"},
		{action{Kind: historyview.Button, Key: "history-submit", Target: "other"}, ""},
		{action{}, ""},
	}
	for _, tc := range cases {
		tc.a.Source = "shortcut"
		p, err := tc.a.Interpret(&meta, &model, func() string { return "shown" })
		if (err != nil) != (tc.id == "") || p.ID != tc.id || p.Registered || p.Input.Page != "" || p.Input.Repository != "" {
			t.Fatal(tc, p, err)
		}
		if tc.id == "history.fold" && (p.Input.Mode != "collapse" || p.Input.ProjectionToken != "rows") {
			t.Fatal(p)
		}
		if tc.id == "layout.panel" && (p.Input.Panel != "search-records" || !*p.Input.Visible) {
			t.Fatal(p)
		}
	}
	a := action{Kind: historyview.MenuAction, Key: "history-submit", Target: "shown", Source: "menu"}
	if _, e := a.Interpret(&meta, &model, func() string { return "old" }); e == nil {
		t.Fatal("stale cursor")
	}
	meta.ComparisonView = "pair"
	if p, e := a.Interpret(&meta, &model, nil); e != nil || p.ID != "comparison.inspect" || p.Input.Target != "shown" {
		t.Fatal(p, e)
	}
	a.Key = "registered"
	if p, e := a.Interpret(&meta, &model, nil); e != nil || !p.Registered || p.Continue || p.ID != "" {
		t.Fatal(p, e)
	}
	a.Source = "other"
	if _, e := a.Interpret(&meta, &model, nil); e == nil {
		t.Fatal("untrusted source")
	}
	meta.LocateMode, meta.Expression = true, true
	for _, name := range []string{"syntax:and", "author"} {
		a = action{Kind: historyview.Edit, Name: "kind", Value: name, Source: "internal"}
		if p, e := a.Interpret(&meta, nil, nil); e != nil || p.ID != "history.find" || p.Input.Query == nil || p.Input.Kind != "commit" || p.Input.Regexp == nil || *p.Input.Regexp {
			t.Fatal(p, e)
		}
	}
	a.Name = "query"
	if p, e := a.Interpret(&meta, nil, nil); e != nil || p.ID != "history.find" || *p.Input.Query != "author" {
		t.Fatal(p, e)
	}
}
