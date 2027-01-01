package cli

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
)

func TestAccessRetainsAuthorizationWithoutReportCounts(t *testing.T) {
	want := Status{Enabled: true, Running: true, ReadOnly: true, Error: "error", InstanceID: "instance", RunID: "run", Protocol: 2,
		CLIPath: "tool", StateDirectory: "state", FeedbackEnabled: true, FeedbackActive: true, UsageRecording: true,
		UsageActive: true, MarkCount: 3, ContentRead: true, ContextLimits: map[string]int{"lines": 8},
		ResultNotifications: "always", ReportVisible: true}
	s := want
	s.FeedbackCount, s.UsageCount = 8, 2
	if !reflect.DeepEqual(s.CommandAccess(), want) || s.FeedbackCount != 8 || s.UsageCount != 2 {
		t.Fatal("access projection changed the report or its authority", s.CommandAccess())
	}
}

type testHost struct {
	input    Inputs
	change   Change
	calls    int
	location Location
	request  automation.Request
	response automation.Response
}

func (*testHost) Closing() bool                    { return false }
func (*testHost) Run() string                      { return "startup" }
func (*testHost) Text(v string) string             { return "app " + v }
func (*testHost) StateToken() cmdkernel.StateToken { panic("must reuse the snapshot") }
func (*testHost) Before() any                      { return "as observed" }
func (*testHost) Specifications() any              { return "as registered" }
func (*testHost) Status() Status                   { return Status{Protocol: 17} }
func (*testHost) Result(id string) (cmdexec.Result, bool) {
	return cmdexec.Result{RequestID: id}, id == "live"
}
func (h *testHost) Context(r automation.Request) automation.Response {
	h.request = r
	return h.response
}
func (h *testHost) Inputs(action Action) Inputs          { return h.input }
func (h *testHost) Matches(m MarkGroup, l Location) bool { return m.Number == 2 && l == h.location }
func (h *testHost) Coordinate(c Change) (feature.Intent[Host], error) {
	h.change = c
	h.calls++
	return nil, nil
}

func TestRegisteredQueriesUseCurrentObservation(t *testing.T) {
	f := Feature()
	if f.Name != "cli" || len(f.States) != 2 || f.States[0].ID != "cli-report" || f.States[1].ID != "cli-marks" || len(f.Commands) != 10 {
		t.Fatal("incomplete CLI registration")
	}
	want := []string{"automation.configure", "automation.report", "automation.context", "automation.status", "ui.state", "ui.commands", "ui.result", "ui.show", "ui.mark.set", "ui.mark.clear"}
	h := &testHost{}
	for i, c := range f.Commands {
		d := c.Definition()
		if d.ID != want[i] || !d.PageForm {
			t.Fatal("changed command", d)
		}
		if !c.Query() {
			if d.Admission != feature.AdmitResolved {
				t.Fatal("action target")
			}
			continue
		}
		if d.Admission != feature.AdmitForeground || d.State != feature.StateObservation || d.Result != feature.ResultObservation || d.Availability != feature.AvailableObservation {
			t.Fatal(d)
		}
		switch d.ID {
		case "ui.commands", "ui.state", "automation.status":
			answer, failure := c.Answer(h, json.RawMessage(`{}`))
			value := map[string]any{"ui.state": "as observed", "ui.commands": "as registered", "automation.status": Status{Protocol: 17}}
			if failure != nil || !reflect.DeepEqual(answer, value[d.ID]) {
				t.Fatal(d.ID, answer, failure)
			}
		case "ui.result":
			x, err := c.Answer(h, json.RawMessage(`{"requestId":"live"}`))
			if err != nil || x.(cmdexec.Result).RequestID != "live" {
				t.Fatal(x, err)
			}
			if x, err = c.Answer(h, json.RawMessage(`{}`)); err == nil || err.Code != "unknown_request" || x != nil {
				t.Fatal(x, err)
			}
		case "automation.context":
			raw := json.RawMessage(`{"run":"r","repository":"a","page":"b","mode":"file","revision":"v","line":"23","count":"2"}`)
			h.response = Response("read", true)
			x, err := c.Answer(h, raw)
			if err != nil || !reflect.DeepEqual(x, h.response) || h.request.Method != "context" || h.request.StartLine != 23 || h.request.LineCount != 2 || h.request.Kind != "file" || h.request.Revision != "v" || h.request.Run != "r" || h.request.Repository != "a" || h.request.Page != "b" {
				t.Fatalf("%+v %v", h.request, err)
			}
			h.response = Error("no_access")
			if _, err := c.Answer(h, raw); err == nil || err.Code != "no_access" || err.Message != "no_access" {
				t.Fatal(err)
			}
			for _, fragment := range []string{`"line":"0"`, `"line":"x"`, `"count":"0"`, `"count":"x"`, `"line":"1000000001"`, `"count":"201"`, `"mode":"junk"`} {
				bad := `{"run":"r","repository":"a","page":"b","mode":"file","revision":"v",` + fragment + "}"
				h.request = automation.Request{}
				if _, err := c.Answer(h, json.RawMessage(bad)); err == nil || err.Code != "invalid_arguments" || h.request.Method != "" {
					t.Fatal(fragment, err, h.request)
				}
			}
		default:
			t.Fatal(d.ID)
		}
	}
	if h.calls != 0 {
		t.Fatal("queries prepared actions")
	}
}
func TestConfigureKeepsIndependentAccessUntilUserChange(t *testing.T) {
	h := &testHost{}
	if _, err := configure(h, ConfigureArgs{}); err == nil || h.calls != 0 {
		t.Fatal("missing choice")
	}
	for _, v := range []Saved{{}, {true, true}, {true, false}, {false, true}} {
		h.input.Saved = v
		restored := Restore(v)
		for _, on := range []bool{false, true} {
			_, err := configure(h, ConfigureArgs{&on})
			change := h.change
			if err != nil || change.Action() != Configure || change.Settings() != (Saved{on, on}) || restored.Save() != v {
				t.Fatal(v, on, err)
			}
			a, b, kind, changed := change.Effect()
			was, now := feature.PanelFact.In(a), feature.PanelFact.In(b)
			if !changed || kind != "automation.configured" || was.Panel != "automation" || was.Visible != v.Enabled || was.Key != cmdkernel.Key(v) || now.Visible != on || now.Key != cmdkernel.Key(Saved{on, on}) {
				t.Fatal(was, now, kind, changed)
			}
		}
	}
}
func TestReportChecksSettingsSessionBeforeClear(t *testing.T) {
	for _, usage := range []bool{false, true} {
		for _, feedback := range []bool{false, true} {
			for _, open := range []bool{false, true} {
				for _, visible := range []bool{false, true} {
					for _, kind := range []string{"show", "hide", "clear", "other"} {
						s := State{}.WithReport(8)
						if visible {
							s = s.WithReport(9)
						}
						h := &testHost{input: Inputs{Usage: usage, Feedback: feedback, Connection: open, Session: 9, State: s}}
						_, err := report(h, ReportArgs{kind})
						if !open || !usage && !feedback || kind == "other" || kind == "clear" && !visible {
							want := "app 请先打开使用报告"
							if !open || !usage && !feedback {
								want = "app CLI 使用记录未开启"
							}
							if err == nil || err.Error() != want || h.calls != 0 {
								t.Fatal(kind, err, want)
							}
							continue
						}
						if err != nil || h.calls != 1 {
							t.Fatal(kind, err)
						}
						c := h.change
						a, b, event, changed := c.Effect()
						before, after := feature.PanelFact.In(a), feature.PanelFact.In(b)
						show := kind == "show"
						if c.Action() != Report || before.Visible != visible || after.Visible != show || before.Panel != "cli-report" || before.SettingsSession != 9 || after.SettingsSession != 9 || event != "automation.report."+kind || changed != (kind == "clear" || visible != show) {
							t.Fatal(kind, before, after, event, changed)
						}
						if u, f, clear := c.ClearReport(); u != usage || f != feedback || clear != (kind == "clear") {
							t.Fatal(u, f, clear)
						}
						if !c.ReportCurrent(s, true, 9) || c.ReportCurrent(s, false, 9) || c.ReportCurrent(s, true, 8) || c.ReportCurrent(s, true, 10) {
							t.Fatal("settings validation")
						}
						different := s.WithReport(0)
						if !visible {
							different = s.WithReport(9)
						}
						if c.ReportCurrent(different, true, 9) {
							t.Fatal("changed report validated")
						}
						next := c.Apply(s, nil)
						if s.ReportVisible(true, 9) != visible || next.ReportVisible(true, 9) != show || next.ReportVisible(true, 8) || next.ReportVisible(false, 9) || next.ReportVisible(true, 0) {
							t.Fatal(kind, visible)
						}
					}
				}
			}
		}
	}
}
func TestMarkAdmissionOwnershipAndDetachedEffects(t *testing.T) {
	actor := collaboration.Actor{ID: "id", ClientID: "cli"}
	group := MarkGroup{Actor: actor, Number: 2, Revision: 7, Items: []MarkItem{{Number: 3, Label: "old"}}, Scene: "private", Document: "private", GrantRevision: 83472, Pose: 9132}
	args := MarkArgs{"2", "7"}
	for _, admission := range []*Admission{nil, {}, {Group: &MarkGroup{Number: 2}}, {Group: &MarkGroup{Revision: 7}}} {
		if _, err := setMark(&testHost{input: Inputs{Admission: admission}}, args); err == nil {
			t.Fatal(admission)
		}
	}
	h := &testHost{input: Inputs{Admission: &Admission{Actor: actor, Group: &group}}}
	_, err := setMark(h, args)
	c := h.change
	if err != nil || c.Action() != Set {
		t.Fatal(err)
	}
	group.Items[0].Label = "input changed"
	was, now, event, changed := c.Effect()
	summary := feature.PanelFact.In(now)
	if len(was.Facts) != 0 || !changed || event != "automation.marks.changed" || summary.Panel != "ai-marks" || summary.Selected != "2" || !summary.Visible || summary.Count != 1 {
		t.Fatal(summary, was, event)
	}
	live := func(g MarkGroup) bool { g.Items[0].Label = "bad"; return true }
	full := func() int { return 32 }
	if c.ValidateMark(live, full) == nil || c.ValidateMark(func(MarkGroup) bool { return false }, nil) == nil || c.ValidateMark(live, func() int { return 31 }) != nil {
		t.Fatal("capacity or view")
	}
	state := c.Apply(State{}.WithReport(9), live)
	if !state.ReportVisible(true, 9) {
		t.Fatal("overwrote report")
	}
	g, ok := state.Mark(2)
	if !ok || g.Items[0].Label != "old" {
		t.Fatal(g)
	}
	g.Items[0].Label = "output"
	state.Groups()[0].Items[0].Label = "output"
	g, _ = state.Mark(2)
	if g.Items[0].Label != "old" {
		t.Fatal(g)
	}
	wire, _ := json.Marshal(g)
	if strings.Contains(string(wire), "private") || strings.Contains(string(wire), "83472") || strings.Contains(string(wire), "9132") {
		t.Fatal("published guard fields", string(wire))
	}
	h.input.State = state
	if _, err := setMark(h, args); err != nil || h.change.ValidateMark(live, nil) != nil {
		t.Fatal("replacement must not require an empty slot", err)
	}
	h.location = Location{"repo", "page", "token"}
	req := clearArgs{args, h.location}
	for _, bad := range []MarkArgs{{"1", "7"}, {"1", "0"}, {"2", "6"}} {
		if _, err := clearMark(h, clearArgs{bad, h.location}); err == nil || err.Error() != "标记已变化，请重新查询" {
			t.Fatal(bad)
		}
	}
	for _, bad := range []collaboration.Actor{{ID: "id"}, {ClientID: "cli"}} {
		h.input.Admission = &Admission{Actor: bad}
		if _, err := clearMark(h, req); err == nil {
			t.Fatal("foreign author", bad)
		}
	}
	h.input.Admission = nil
	if _, err := clearMark(h, clearArgs{MarkArgs: args}); err == nil {
		t.Fatal("lost view")
	}
	if _, err := clearMark(h, req); err != nil {
		t.Fatal(err)
	}
	h.input.Admission = &Admission{Actor: actor}
	if _, err := clearMark(h, clearArgs{MarkArgs: args}); err != nil {
		t.Fatal("verified author", err)
	}
	c = h.change
	_, cleared, _, _ := c.Effect()
	if m := feature.PanelFact.In(cleared); c.Action() != Clear || m.Visible || m.Count != 0 || m.Selected != "2" {
		t.Fatal(m)
	}
	if _, ok := c.Apply(state, nil).Mark(2); ok {
		t.Fatal("not removed")
	}
	if _, ok := state.Mark(2); !ok {
		t.Fatal("mutated old state")
	}
}
func TestRevokeLineMarksAndEvictOnlyFirstInactiveGroup(t *testing.T) {
	var s State
	if s.Groups() != nil {
		t.Fatal("empty state")
	}
	for n := uint64(128); n > 0; n-- {
		group := MarkGroup{Number: n, Items: []MarkItem{{Number: n}}}
		if n == 3 || n == 4 {
			group.Items = append(group.Items, MarkItem{Target: ViewTarget{Start: 1}})
		}
		s = s.withGroup(group, false, nil)
	}
	groups := s.Groups()
	if len(groups) != 128 || groups[0].Number != 1 || groups[127].Number != 128 || MarkItemCount(groups) != 130 {
		t.Fatal("group order")
	}
	next := s.WithoutContent()
	if len(next.Groups()) != 126 || len(s.Groups()) != 128 {
		t.Fatal("revoke")
	}
	if _, ok := next.Mark(3); ok {
		t.Fatal("line group")
	}
	var visited []uint64
	next = s.withGroup(MarkGroup{Number: 129}, false, func(g MarkGroup) bool {
		visited = append(visited, g.Number)
		g.Items[0].Number = 0
		return g.Number == 1
	})
	if !slices.Equal(visited, []uint64{1, 2}) || len(next.Groups()) != 128 || s.Groups()[0].Items[0].Number != 1 {
		t.Fatal(visited)
	}
	if _, ok := next.Mark(2); ok {
		t.Fatal("inactive group not evicted")
	}
	if _, ok := s.Mark(2); !ok {
		t.Fatal("input changed")
	}
}
func TestShowCheckPrecedesLookupAndUsesOriginalView(t *testing.T) {
	h := &testHost{}
	l := Location{"repo", "page", "tag"}
	if _, err := show(h, l); err != nil || h.change.Action() != Show || h.change.Location() != l {
		t.Fatal(err)
	}
	for _, v := range []struct {
		front, admitted   bool
		original, current string
		reads             int
		valid             bool
	}{
		{false, true, "tag", "tag", 0, false}, {true, false, "tag", "tag", 0, false}, {true, true, "bad", "tag", 0, false}, {true, true, "tag", "bad", 1, false}, {true, true, "tag", "tag", 1, true},
	} {
		calls := 0
		err := h.change.CheckShow(v.front, v.admitted, v.original, func() string { calls++; return v.current })
		var refusal *feature.Rejection
		if (err == nil) != v.valid || calls != v.reads || err != nil && (!errors.As(err, &refusal) || refusal.Code != "view_changed") {
			t.Fatal(v, calls, err)
		}
	}
}

func TestAbsentContextWindowAndReportAndMarkReplacement(t *testing.T) {
	req, ok := (ContextArgs{Run: "a", Page: "b", Repository: "c", Mode: "summary"}).request()
	if !ok || req.StartLine != 0 || req.LineCount != 0 {
		t.Fatal(req)
	}
	s := State{marks: map[uint64]MarkGroup{}}
	for i := range 128 {
		s.marks[uint64(i+1)] = MarkGroup{Number: uint64(i + 1)}
	}
	next := s.withGroup(MarkGroup{Number: 128, Revision: 2}, true, nil)
	if len(next.marks) != 128 || next.marks[128].Revision != 2 || s.marks[128].Revision != 0 {
		t.Fatal("eviction while replacing")
	}
}
