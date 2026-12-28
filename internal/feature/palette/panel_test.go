package palette

import (
	"reflect"
	"slices"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/commandview"
	"xggit/internal/feature"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
)

func TestFormAndReadingAreOwned(t *testing.T) {
	values := map[string]string{"page": "a", "n": "one"}
	reading := &stdreader.ReadingState{Y: 3, Folds: [][2]int{{1, 3}}}
	initial := State{}.Restore(SavedPanel{ID: "custom.action", Open: true, Reading: reading, ScrollY: 20, OutputExpanded: true}, values)
	values["page"] = "b"
	reading.Folds[0][1] = 8
	if !initial.Open() || initial.ID() != "custom.action" || initial.Value("page") != "a" || initial.Reading().Folds[0][1] != 3 || !initial.Expanded() || initial.Scroll().Y != 20 || initial.InputSession() != 1 || initial.Session() != 1 || initial.ReadingVersion() != 1 || initial.Revision() != 1 {
		t.Fatal(initial)
	}
	detached := initial.Save()
	detached.Values["n"] = "other"
	detached.Reading.Folds[0][1] = 10
	initial.Values()["n"] = "again"
	initial.Reading().Folds[0][1] = 12
	if initial.Value("n") != "one" || initial.Reading().Folds[0][1] != 3 {
		t.Fatal(initial)
	}
	next := initial.WithPageTarget(22).WithReaderAction(*reading, true, true).WithScroll(commandview.Reading{Y: 12})
	reading.Y = 19
	if next.Reading().Y != 3 || !next.Reveal() || next.ReadingVersion() != 2 || next.FocusSerial() != 1 || next.Scroll().Y != 12 || next.PageTarget() != 22 || initial.PageTarget() != 0 || initial.FocusSerial() != 0 || initial.Reveal() {
		t.Fatal(next, initial)
	}
	prior := next.Summary("run")
	changed := next.WithField("page", "x")
	if changed.Value("page") != "x" || next.Value("page") != "a" || prior.Token == changed.Summary("run").Token || prior.Token == next.Summary("again").Token || prior.Key != next.Fact().Key || prior.Fields != 2 || prior.Bytes != 9 {
		t.Fatal(prior, changed)
	}
	closed := initial.Closed().Closed()
	if closed.Open() || closed.Session() != 2 || closed.WithVisibility(true, 3).InputSession() != 2 {
		t.Fatal(closed)
	}
}
func TestOpenPrefillAndTypedDraft(t *testing.T) {
	h := sample()
	for _, args := range []OpenArgs{{Operation: "inspect", Target: "bad"}, {Operation: "inspect", Fields: []cmdexec.FormField{{}}}, {Operation: "missing"}, {Fields: []cmdexec.FormField{{}}}, {Target: "missing"}} {
		if _, e := open(h, args); e == nil || h.proposed != nil {
			t.Fatal(args, e)
		}
	}
	if _, e := open(h, OpenArgs{Operation: "inspect"}); e != nil {
		t.Fatal(e)
	}
	if open := h.proposed.Opening(true); open.Panel != "commands" || !open.Operation || !h.proposed.Native().bind {
		t.Fatal(open)
	}
	before, after, kind, changed := h.proposed.Effect()
	if !changed || kind != "command.form.applied" || feature.PanelFact.In(before).CommandID != "" || feature.PanelFact.In(after).CommandID != "custom.action" {
		t.Fatal(kind)
	}
	if h.w.Panel.ID() != "" || h.defaults["choice"] != "one" {
		t.Fatal("early publication")
	}
	h.install(t, "")
	if h.w.Panel.Value("choice") != "two" || h.w.Panel.InputSession() != 1 || h.w.Panel.Revision() != 1 {
		t.Fatal(h.w.Panel)
	}
	args := FormArgs{Mode: "edit", Fields: []cmdexec.FormField{{Name: "choice", Value: "one"}}}
	if _, err := form(h, args); err == nil {
		t.Fatal("closed form")
	}
	h.w.Panel = h.w.Panel.WithVisibility(true, 1)
	for _, bad := range []FormArgs{
		{Mode: "bad"}, {Mode: "edit", ProjectionToken: "stale", Fields: args.Fields}, {Mode: "edit", Target: "ui.state", Fields: args.Fields}, {Mode: "edit"},
		{Mode: "edit", Fields: make([]cmdexec.FormField, 129)},
		{Mode: "edit", Fields: []cmdexec.FormField{{Name: "choice", Value: "three"}}},
		{Mode: "edit", Fields: []cmdexec.FormField{{Name: "state"}}},
		{Mode: "edit", Fields: []cmdexec.FormField{{Name: "extra", Value: "maybe"}}},
		{Mode: "edit", Fields: []cmdexec.FormField{{Name: "page"}, {Name: "page"}}},
		{Mode: "edit", Fields: []cmdexec.FormField{{Name: "unknown"}}},
	} {
		if _, e := form(h, bad); e == nil || h.proposed != nil {
			t.Fatal(bad, e)
		}
	}
	args.ProjectionToken = h.w.Panel.Summary("run").Token
	if _, e := form(h, args); e != nil || h.proposed.Native().bind {
		t.Fatal(e)
	}
	h.install(t, "")
	if h.w.Panel.Value("choice") != "one" || h.w.Panel.Revision() != 2 || h.w.Panel.InputSession() != 2 {
		t.Fatal(h.w.Panel)
	}
	if _, e := form(h, args); e == nil {
		t.Fatal("stale token")
	}
	args.ProjectionToken = ""
	args.Fields[0].Name = "page"
	if _, e := form(h, args); e != nil || !h.proposed.Native().bind {
		t.Fatal(e)
	}
	h.install(t, "")
	if h.w.Panel.Value("page") != "one" {
		t.Fatal(h.w.Panel)
	}
}
func TestSubmissionFollowsDeclaredFields(t *testing.T) {
	params := []feature.Parameter{{Name: "a", Type: "boolean"}, {Name: "b", Type: "string", Required: true}, {Name: "n", Type: "integer"}, {Name: "query"}, {Name: "omit"}, {Name: "items", Type: "object[]"}, {Name: "clear"}, {Name: "hidden", Type: "object"}, {Name: "empty", Type: "integer"}, {Name: "raw", Type: "string[]"}}
	p := State{}.WithForm("new", map[string]string{"a": "true", "n": "17", "items": `[{"a":1}]`, "hidden": "not-json", "never": "extra"})
	value := p.Arguments(params, func(k string, v map[string]string) bool { v["n"] = "42"; return k != "hidden" }, func(k string) bool { return k == "clear" })
	if string(value) != `{"a":true,"b":"","clear":"","items":[{"a":1}],"n":17,"query":""}` || p.Value("n") != "17" {
		t.Fatal(string(value), p)
	}
	if got := p.WithField("n", "wrong").Arguments(params[2:3], nil, nil); string(got) != `{"n":"wrong"}` {
		t.Fatal(string(got))
	}
	if got := p.Arguments(params, nil, nil); len(got) != 0 {
		t.Fatal("malformed raw value should fail")
	}
	if got := UserDefaults([]feature.Parameter{{Type: "string", Name: "choice", Required: true, Enum: []string{"a", "b"}}, {Type: "boolean", Name: "flag"}, {Name: "items", Type: "string[]"}, {Name: "optional", Type: "string", Enum: []string{"x"}}}); !reflect.DeepEqual(got, map[string]string{"choice": "a", "flag": "false", "items": "[]"}) {
		t.Fatal(got)
	}
}

func TestOpeningRetainsOperationOwnerAndNativeOrder(t *testing.T) {
	c := Change{}
	if plan := c.Opening(true); plan.Panel != "" || plan.Dismiss != nil {
		t.Fatal(plan)
	}
	c.open, c.operation = true, true
	if plan := c.Opening(false); !plan.Operation || plan.Form || !slices.Equal(plan.Dismiss, []string{"command-library", "catalog"}) {
		t.Fatal(plan)
	}
	c.kind = "command.form.applied"
	if plan := c.Opening(true); !plan.Operation || !plan.Form || !slices.Equal(plan.Dismiss, []string{"command-library", "catalog", "operations"}) {
		t.Fatal(plan)
	}
	c.operation = false
	if plan := c.Opening(true); plan.Operation || len(plan.Dismiss) != 2 {
		t.Fatal(plan)
	}
	var calls []string
	m := Mounts{BindPage: func() { calls = append(calls, "bind") }, ShowOutput: func() { calls = append(calls, "show") }, Remove: func(id string) { calls = append(calls, "remove "+id) }, Update: func(id string) { calls = append(calls, "update "+id) }, Find: func(id string) { calls = append(calls, "find "+id) }}
	c.Native().Place(m)
	if calls != nil {
		t.Fatal(calls)
	}
	c.bind, c.find, c.remove, c.update, c.output = true, true, "old", "current", readingcontrol.NewCodeText("output", "abc")
	c.Native().Place(m)
	if !slices.Equal(calls, []string{"bind", "show", "remove old", "update current", "find current"}) {
		t.Fatal(calls)
	}
}
