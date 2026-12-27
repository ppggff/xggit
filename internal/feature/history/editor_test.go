package history

import (
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/searchterm"
)

func TestDraftChangesLeaveTheAppliedQueryAlone(t *testing.T) {
	q := gitread.Query{Path: "applied", Since: "old", Until: "end", Text: "term", Kind: "提交信息"}
	v := DraftView{History: true, FocusSerial: 12, RecordFilter: "old record", HasCondition: func(key string) bool { return key == "active" || strings.HasPrefix(key, "filter:") }}
	draft := historyread.NewDraft().WithText("draft").WithKind("作者").WithRegexp(true).WithFilter(gitread.HistoryFilter{Path: "typed", Since: "first", Until: "last"})
	base := State{}.WithDraft(draft).WithQuery(q)
	edit := func(s State, r DraftEdit) DraftChange {
		t.Helper()
		change, err := s.EditDraft(r, v)
		if err != nil {
			t.Fatal(r, err)
		}
		if change.Next.Criteria() != s.Criteria() || s.Draft().Text() != draft.Text() && s.Draft().Text() != "term" {
			t.Fatal("unexpected query", change.Next.Criteria())
		}
		return change
	}
	marked := edit(base, DraftEdit{Target: "mark:filter:0"})
	if marked.Before.Kind != "history-term-selection" || marked.After == marked.Before || marked.Next.TermSelection().Token() == base.TermSelection().Token() {
		t.Fatal("selection", marked.After)
	}
	term := edit(base, DraftEdit{Target: "term:0"})
	if !term.Focus || term.Next.Draft().Text() != "term" || term.Next.ConditionFocus() != "text" || term.Next.Draft().Term() != "0" || term.After.Serial != 13 {
		t.Error("term", term.After)
	}
	for _, tc := range []struct {
		request DraftEdit
		old     State
	}{
		{DraftEdit{Query: cmdexec.Text("kept")}, term.Next},
		{DraftEdit{Regexp: cmdexec.Bool(true)}, term.Next.WithDraft(term.Next.Draft().WithText(""))},
	} {
		change, err := tc.old.EditDraft(tc.request, v)
		if err != nil || change.Next.Draft().Term() != "0" {
			t.Error("lost pending term", err)
		}
	}
	if _, err := base.EditDraft(DraftEdit{Target: "pair:filter:gone"}, v); err == nil || err.Error() != "分组已变化" {
		t.Error("lost pair error", err)
	}
	for _, field := range []string{"term:0", "mark:filter:0", "search-records"} {
		if _, err := base.EditDraft(DraftEdit{Target: field}, DraftView{Search: true}); err == nil || err.Error() != "当前页面不支持历史筛选" {
			t.Error(field, err)
		}
	}
	clear := edit(term.Next, DraftEdit{Query: cmdexec.Text("")})
	if clear.Next.Draft().Term() != "" || clear.Next.Draft().Text() != "" || term.Next.Draft().Term() != "0" {
		t.Error("clear edited term")
	}
	for _, field := range []string{"path", "since", "until"} {
		changed := edit(base, DraftEdit{Target: field, Query: cmdexec.Text("new")})
		before, got := draft.Filter(), changed.Next.Draft().Filter()
		switch field {
		case "path":
			before.Path = "new"
		case "since":
			before.Since = "new"
		case "until":
			before.Until = "new"
		}
		if got != before || changed.Before == changed.After || changed.Focus {
			t.Error(field, got)
		}
		focus := edit(base, DraftEdit{Target: field})
		if !focus.Focus || focus.Next.ConditionFocus() != field || focus.Next.Draft().Filter().Path != "applied" || !focus.Next.FiltersOpen() || focus.After.Target != 1 {
			t.Error("focus", field)
		}
	}
	for _, tc := range []struct {
		key, field, path string
		show             bool
	}{
		{"text", "text", "typed", false}, {"active", "path", "applied", true}, {`filter:{"path":"named"}`, "path", "named", true},
	} {
		c := edit(base, DraftEdit{Target: tc.key})
		if !c.Focus || c.Next.ConditionFocus() != tc.field || c.Next.FiltersOpen() != tc.show || c.Next.Draft().Filter().Path != tc.path {
			t.Error(tc, c.After)
		}
	}
	kept := edit(base.WithFiltersOpen(true), DraftEdit{Target: "text"})
	if !kept.Next.FiltersOpen() {
		t.Error("focus hid filters")
	}
	records := edit(base, DraftEdit{Target: "search-records", Query: cmdexec.Text("new")})
	if !records.FilterRecords || records.RecordFilter != "new" || records.Next.Draft().Text() != "draft" || records.Before.Bytes != len(v.RecordFilter) {
		t.Error(records.After)
	}
	if base.Draft().Filter().Path != "typed" || base.ConditionFocus() != "" || base.FiltersOpen() || base.Draft().Term() != "" {
		t.Fatal("changed source")
	}
}
func TestDraftKindsAndRejections(t *testing.T) {
	s := State{}.WithDraft(historyread.NewDraft().WithText("input").WithKind("作者").WithRegexp(true))
	v := DraftView{History: true}
	for _, id := range []string{"date", "path", "message"} {
		change, err := s.EditDraft(DraftEdit{Kind: id}, v)
		if err != nil || change.Next.Draft().Kind() != searchterm.Kind(id) || change.Next.Draft().Regexp() != (id == "message") || change.After.Value != id || change.Next.Draft().Text() != "input" {
			t.Error(id, err)
		}
	}
	c, err := s.EditDraft(DraftEdit{Target: "text", Query: cmdexec.Text("new"), Kind: "date", Regexp: cmdexec.Bool(true)}, v)
	if err != nil || !c.After.Regexp || c.Next.Draft().Text() != "new" || c.Before.Value != "author" {
		t.Error(c.After, err)
	}
	c, err = s.WithDraft(s.Draft().WithKind(gitread.ExpressionKind)).EditDraft(DraftEdit{Regexp: cmdexec.Bool(false)}, v)
	if err != nil || c.Next.Draft().Text() != "" || c.Next.Draft().Kind() != "提交" || c.Next.Draft().Regexp() {
		t.Error(c.After, err)
	}
	c, err = s.EditDraft(DraftEdit{Query: cmdexec.Text("code")}, DraftView{Search: true})
	if err != nil || c.Next.Draft().Text() != "code" || !c.Next.Draft().Regexp() {
		t.Fatal(c.After, err)
	}
	for _, bad := range []DraftEdit{{}, {Target: "mark:bad"}, {Target: "pair:bad"}, {Target: "term:99"}, {Target: "unknown"}, {Target: "unknown", Query: cmdexec.Text("x")}, {Target: "path", Kind: "message"}, {Target: "since", Regexp: cmdexec.Bool(true)}} {
		if _, err := s.EditDraft(bad, v); err == nil {
			t.Error("accepted", bad)
		}
	}
	for _, bad := range []DraftEdit{{Kind: "date"}, {Target: "path"}, {Target: "mark:bad"}, {Target: "term:1"}} {
		if _, err := s.EditDraft(bad, DraftView{Search: true}); err == nil {
			t.Error("search page", bad)
		}
	}
	if _, err := s.EditDraft(DraftEdit{Query: cmdexec.Text("x")}, DraftView{}); err == nil {
		t.Error("missing page")
	}
	if _, err := s.EditDraft(DraftEdit{Target: "unknown"}, DraftView{History: true, HasCondition: func(string) bool { return false }}); err == nil {
		t.Error("unavailable condition")
	}
}
