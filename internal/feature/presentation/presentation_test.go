package presentation

import (
	"strconv"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
)

type testHost struct {
	featuretest.Host
	got, top string
	input    bool
}

func (h *testHost) AllowsInput() bool   { return h.input }
func (h *testHost) ListBlocked() string { return h.top }
func (h *testHost) Configure(r EditorRequest) (feature.Intent[Host], error) {
	h.got = "editor " + r.Page
	return nil, nil
}
func (h *testHost) Resize(r ResizeRequest) (feature.Intent[Host], error) {
	h.got = "size " + r.Value
	return nil, nil
}
func (h *testHost) Reset(r cmdexec.Address) (feature.Intent[Host], error) {
	h.got = "reset " + r.Page
	return nil, nil
}
func (h *testHost) Show(r PanelRequest) (feature.Intent[Host], error) {
	h.got = "panel " + r.Panel
	return nil, nil
}
func (h *testHost) Input(r InputRequest) (feature.Intent[Host], error) {
	h.got = "input " + r.Target
	return nil, nil
}
func (h *testHost) Top(r cmdexec.Address) (feature.Intent[Host], error) {
	h.got = "top " + r.Page
	return nil, nil
}

func TestDisplayRequests(t *testing.T) {
	h := &testHost{top: "waiting"}
	commands := featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
	for _, tc := range []struct{ id, raw, want string }{
		{"editor.configure", `{"scope":"page","page":"p"}`, "editor p"},
		{"editor.configure", `{"scope":"defaults"}`, "editor "},
		{"layout.resize", `{"value":"100"}`, "size 100"},
		{"layout.reset", `{"page":"here"}`, "reset here"},
		{"layout.panel", `{"panel":"details","visible":false}`, "panel details"},
		{"search.input", `{"target":"since"}`, "input since"},
		{"page.top", `{"page":"p"}`, "top p"},
	} {
		if _, err := commands.Prepare(tc.id, tc.raw); err != nil || h.got != tc.want {
			t.Error(tc, h.got, err)
		}
	}
	if _, err := commands.Prepare("editor.configure", `{"scope":"page"}`); err == nil {
		t.Error("accepted page settings without a target")
	}
	if unavailable(h, feature.Question{Command: "page.top"}) != "waiting" || unavailable(h, feature.Question{Command: "search.input"}) == "" {
		t.Error("missing availability")
	}
	h.input = true
	if unavailable(h, feature.Question{Command: "search.input"}) != "" {
		t.Error("available input refused")
	}
	empty := cmdexec.Text("")
	for _, tc := range []struct {
		r      InputRequest
		clears bool
	}{
		{InputRequest{Query: empty}, true}, {InputRequest{Query: empty, Target: "text"}, true}, {InputRequest{}, false}, {InputRequest{Query: cmdexec.Text("x")}, false}, {InputRequest{Query: empty, Target: "path"}, false},
	} {
		if tc.r.ClearsReference() != tc.clears {
			t.Error(tc)
		}
	}
}

func TestEditorChoices(t *testing.T) {
	old := Editor{Layout: 1, TabSize: 4, SourceWrap: true, DiffContext: "3"}
	for _, r := range []EditorRequest{
		{Scope: "page"}, {Scope: "page", WrapEditor: "source", Columns: "1"}, {Scope: "page", TabWidth: "8"}, {Scope: "unknown", Context: "5"},
	} {
		if changed, err := r.Edit(old, false); err == nil || changed != old {
			t.Error("invalid edit", r, changed, err)
		}
	}
	page := EditorRequest{Scope: "page", Columns: "2"}
	if _, err := page.Edit(old, true); err == nil {
		t.Error("allowed restoring page")
	}
	changed, err := page.Edit(old, false)
	if err != nil || changed.Summary().Columns != 2 || !changed.SourceWrap || changed.Wrap || old.Summary().Columns != 1 {
		t.Error(changed, err)
	}
	for _, tc := range []struct {
		target              string
		value, diff, source bool
	}{
		{"source", false, false, false}, {"source", true, false, true}, {"diff", true, true, true}, {"diff", false, false, true}, {"", true, true, true}, {"", false, false, false},
	} {
		r := EditorRequest{Scope: "page", WrapEditor: tc.target, Wrap: &tc.value}
		next, err := r.Edit(old, false)
		if err != nil || next.Wrap != tc.diff || next.SourceWrap != tc.source || next.TabSize != old.TabSize || next.Layout != old.Layout || next.DiffContext != old.DiffContext {
			t.Error(tc, next, err)
		}
	}
	for _, r := range []EditorRequest{
		{Scope: "defaults", TabWidth: "8"}, {Scope: "defaults", Whitespace: cmdexec.Bool(true)}, {Scope: "defaults", Context: "full"}, {Scope: "defaults", Columns: "1"},
	} {
		got, err := r.Edit(Editor{}, true)
		if err != nil || got == (Editor{}) || r.Context != "" && got.DiffContext != "full" || r.TabWidth != "" && got.TabSize != 8 || r.Whitespace != nil && !got.ShowWhitespace || r.Columns != "" && got.Layout != 1 {
			t.Error(r, got, err)
		}
	}
}

func TestDividerLimitsAndVisibility(t *testing.T) {
	ready := Parts{Search: true, Diff: true, Commit: true}
	if _, _, err := (ResizeRequest{Panel: "diff-sides", Value: "100"}).Change(32, Parts{}); err == nil || err.Error() != "Diff 左侧比例须大于 0 且小于 100" {
		t.Error("size conflict precedence", err)
	}
	for _, tc := range []struct {
		panel     string
		shared    bool
		good, bad []string
	}{
		{"sidebar", false, []string{"100", "10000"}, []string{"99", "10001", "NaN", "bad"}},
		{"history", false, []string{"101"}, nil}, {"files", false, []string{"980"}, nil},
		{"search-results", true, []string{"10", "90"}, []string{"9", "91"}},
		{"diff-sides", true, []string{"0.1", "99.9"}, []string{"0", "100", "NaN", "bad"}},
		{"commit-info", true, []string{"100"}, []string{"55"}},
		{"unsupported", false, nil, []string{"100"}},
	} {
		if Shared(tc.panel) != tc.shared {
			t.Error(tc.panel)
		}
		for _, value := range tc.good {
			r := ResizeRequest{Panel: tc.panel, Value: value}
			before, after, err := r.Change(32, ready)
			want, _ := strconv.ParseFloat(value, 32)
			if err != nil || before.Size != 32 || after.Size != float32(want) || before.Field != tc.panel || after.Kind != "layout-size" {
				t.Error(tc, r, err)
			}
			if tc.shared {
				if _, _, err := r.Change(32, Parts{}); err == nil {
					t.Error("missing panel", r)
				}
			}
		}
		for _, value := range tc.bad {
			if _, _, err := (ResizeRequest{Panel: tc.panel, Value: value}).Change(32, ready); err == nil {
				t.Error(tc.panel, value)
			}
		}
	}
	if _, _, err := (ResizeRequest{Panel: "search-results", Value: "30"}).Change(40, Parts{Search: true, Waiting: true}); err == nil {
		t.Error("pending search")
	}
	for _, panel := range []string{"details", "files", "sidebar"} {
		next := (PanelRequest{Panel: panel, Visible: cmdexec.Bool(true)}).Apply(feature.PresentationSummary{Focused: true})
		if !next.Visible || next.DetailsVisible != (panel == "details") || next.Focused == (panel == "details") || next.FilesVisible != (panel == "files") {
			t.Error(panel, next)
		}
	}
	for _, field := range []string{"history", "todo"} {
		before, after := Top(feature.PresentationSummary{Field: field, Serial: 3, Size: 2, Target: 1})
		if before.Kind != "page-list-position" || after.Size != 0 || after.Target != 0 || field == "todo" && after.Serial != 0 || field == "history" && after.Serial != 4 {
			t.Error(before, after)
		}
	}
}

func TestMoveListChecksAccessBeforeCaptureAndPublication(t *testing.T) {
	for _, v := range []ListAccess{{Missing: true}, {Restoring: true}, {SearchPending: true, Bound: true}, {}} {
		reason := "请等待页面恢复完成"
		if v == (ListAccess{}) {
			reason = "当前页面没有可滚动的列表"
		}
		_, _, move, err := v.Plan(nil)
		if v.Disabled() != reason || err == nil || err.Error() != reason || move != nil {
			t.Fatalf("access %v error %v", v, err)
		}
	}
	moved := false
	b, a, move, err := (ListAccess{Bound: true}).Plan(func() (feature.PresentationSummary, func()) {
		return feature.PresentationSummary{Field: "todo", Serial: 3, Size: 4}, func() { moved = true }
	})
	if err != nil || moved || move == nil || b.Kind != "page-list-position" || b.Serial != 3 || b.Size != 4 || a.Size != 0 || a.Serial != 0 {
		t.Fatalf("plan %v %v %v", b, a, err)
	}
	move()
	if !moved {
		t.Fatal("no move")
	}
}
