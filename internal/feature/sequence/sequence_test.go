package sequence

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"
	"xggit/internal/commandschema"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
)

func TestFrozenDefinitionsAndDerivedEligibility(t *testing.T) {
	const leaf = "extension.call"
	s := func(id, cmd string) commandschema.Step {
		return commandschema.Step{ID: id, Command: cmd, Version: 1, Arguments: json.RawMessage("{}")}
	}
	def := func(id string, steps ...commandschema.Step) *commandschema.Definition {
		return &commandschema.Definition{Version: 1, Revision: 3, ID: id, Name: id, Kind: "composite", Steps: steps}
	}
	child := def("user.child", s("one", leaf))
	root := def("user.root", s("a", child.ID), s("b", child.ID))
	spec := commandschema.Spec{Version: 1, Standalone: true}
	reg := commandschema.Registry{Lookup: func(id string) (commandschema.Spec, bool) { return spec, id == leaf }, Exists: func(id string) bool { return id == leaf }}
	entries := map[string]*commandschema.Definition{child.ID: child, root.ID: root}
	freeze := func(limit int) (*Plan, error) {
		return Freeze(root.ID, reg, func(id string) *commandschema.Definition { return entries[id] }, limit)
	}
	if _, err := freeze(2); err == nil || err.Error() != "此命令暂不支持组合执行："+leaf {
		t.Fatal(err)
	}
	spec.Standalone = false
	root.Undo = "group"
	if _, err := freeze(1); err == nil || err.Error() != "可逆组合最多 50 个步骤" {
		t.Fatal(err)
	}
	if _, err := freeze(2); err == nil || err.Error() != "此步骤不支持组合撤销："+leaf {
		t.Fatal(err)
	}
	spec.Reversible = true
	plan, err := freeze(2)
	if err != nil || plan.Count() != 2 || plan.Leaves(root.ID) != 2 || plan.Leaves(child.ID) != 1 {
		t.Fatal(plan, err)
	}
	child.Steps[0].Command = "changed"
	child.Revision = 4
	plan.Definition(child.ID).Steps[0].Command = "alias"
	plan.Revisions()[root.ID] = 9
	if d := plan.Definition(child.ID); d.Steps[0].Command != leaf || d.Revision != 3 || plan.Revisions()[root.ID] != 3 || plan.Definition("unknown") != nil {
		t.Fatal(d)
	}
	if p := Inverse(root); p.Count() != 2 || p.Definition(root.ID).Name != root.ID {
		t.Fatal(p)
	}
	delete(entries, child.ID)
	if _, err := freeze(2); err == nil || err.Error() != "引用定义不可用" {
		t.Fatal(err)
	}
	delete(entries, root.ID)
	if _, err := freeze(2); err == nil || err.Error() != "用户定义不可运行，请先校验已保存定义" {
		t.Fatal(err)
	}
}

func TestBindingsAreTypedAndDoNotInterpolate(t *testing.T) {
	d := &commandschema.Definition{Parameters: []commandschema.Input{{Name: "v", Type: "string", Required: true}}}
	for _, bad := range []string{"", "null", "[]", `{"v":0}`, `{"extra":"","v":""}`, `{"v":"1","v":""}`, strings.Repeat(" ", 16<<10) + "{}"} {
		if _, err := Inputs(d, []byte(bad)); err == nil {
			t.Error(len(bad))
		}
	}
	values, err := Inputs(d, []byte(`{"v":"<a>"}`))
	if err != nil {
		t.Fatal(err)
	}
	s := commandschema.Step{Arguments: json.RawMessage(`{"q":false}`), Bindings: []commandschema.Binding{
		{Source: "input", Input: "v", Argument: "p"}, {Source: "input", Input: "missing", Argument: "optional"}, {Source: "step", Step: "earlier", Field: "path", Argument: "file"},
	}}
	for _, prev := range []map[string]Step{nil, {"earlier": {Status: "failed"}}} {
		if _, err := Arguments(values, prev, s); err == nil {
			t.Error(prev)
		}
	}
	got, e := Arguments(values, map[string]Step{"earlier": {Status: "completed", Outputs: map[string]string{"path": "a/b"}}}, s)
	if e != nil || string(got) != `{"file":"a/b","p":"<a>","q":false}` {
		t.Fatal(string(got), e)
	}
}

func runForTest(id string) Run {
	return Run{RequestID: id, DefinitionID: "user.seq", Revision: 1, Started: time.Unix(1, 0), Status: "accepted", Definitions: map[string]uint64{"user.seq": 1}, Steps: []Step{{Status: "accepted", Outputs: map[string]string{"path": "first"}}}, Total: 1}
}
func TestRestoreIsBoundedDetachedHistory(t *testing.T) {
	var s State
	for i := 0; i < 12; i++ {
		v := runForTest(strconv.Itoa(i))
		prev := s
		s = s.WithCompleted(v)
		v.Steps[0].Outputs["path"] = "polluted"
		if _, ok := prev.Result(v.RequestID); ok {
			t.Fatal("prior value changed")
		}
	}
	live := map[string]Run{"b": runForTest("b"), "a": runForTest("a")}
	report := Report(s, live, func(v Run) Run { return v })
	if report.Live != 2 || len(report.Runs) != 12 || report.Runs[0].RequestID != "2" || report.Runs[10].RequestID != "a" || report.Runs[11].RequestID != "b" {
		t.Fatal(report)
	}
	report.Runs[0].Steps[0].Outputs["path"] = "changed"
	report.Runs[11].Definitions["user.seq"] = 7
	if v, ok := s.Result("2"); !ok || v.Steps[0].Outputs["path"] != "first" || live["b"].Definitions["user.seq"] != 1 {
		t.Fatal(v)
	}
	saved := report.Save()
	if len(saved) != 10 || saved[0].RequestID != "4" {
		t.Fatal(saved)
	}
	saved[1].Revision = 0
	restored := Restore(append([]Run{runForTest("early")}, saved...), func(key string) string { return "@" + key })
	saved[0].Steps[0].Outputs["path"] = "changed"
	if _, ok := restored.Result("early"); ok {
		t.Fatal("applied limit after filtering")
	}
	if _, ok := restored.Result("5"); ok {
		t.Fatal("accepted invalid record")
	}
	v, ok := restored.Result("4")
	if !ok || !v.Historical || v.Status != "interrupted" || v.Cause != "interrupted" || v.Error == nil || v.Error.Code != "interrupted" || v.Error.Message != "@重启后未继续执行组合" || v.Steps[0].Status != "interrupted" || v.Steps[0].Outputs["path"] != "first" || saved[0].Status != "accepted" {
		t.Fatal(v)
	}
	v.Error.Message = "tampered"
	v.Definitions["user.seq"] = 8
	if again, _ := restored.Result("4"); again.Error.Message == v.Error.Message || again.Definitions["user.seq"] != 1 {
		t.Fatal(again)
	}
}

type testHost struct {
	featuretest.Host
	live, known bool
	requests    []Cancel
}

func (h *testHost) Live(string) bool { return h.live }
func (h *testHost) SequenceResult(id string) (Run, bool) {
	if h.live {
		panic("cancellation queried a live result")
	}
	return runForTest(id), h.known
}
func (h *testHost) RequestCancel(c Cancel) (feature.Intent[Host], error) {
	h.requests = append(h.requests, c)
	return nil, nil
}
func TestCancelQueriesOnlyKnownRuns(t *testing.T) {
	h := &testHost{}
	args := target{"test"}
	if _, err := cancel(h, args); err == nil || len(h.requests) != 0 {
		t.Fatal(err, h.requests)
	}
	if _, e := result(h, args); e == nil || e.Code != "unknown_request" {
		t.Fatal(e)
	}
	h.known = true
	if x, e := result(h, args); e != nil || x.(Run).RequestID != "test" || len(h.requests) != 0 {
		t.Fatal(x, e)
	}
	for _, live := range []bool{false, true} {
		h.live = live
		if _, err := cancel(h, args); err != nil {
			t.Fatal(err)
		}
		c := h.requests[len(h.requests)-1]
		after, k, changed := c.Effect()
		if changed != live || c.ID() != "test" || k != "sequence.cancel.requested" || live && feature.PanelFact.In(after).CommandID != "test" || !live && len(after.Facts) != 0 {
			t.Fatal(c, after, k, changed)
		}
	}
	if len(Feature().Commands) != 2 {
		t.Fatal("registration")
	}
}

func TestCurrentStepOnlyNamesTheMostRecentKnownCommand(t *testing.T) {
	title := func(id string) (string, bool) { return "Title", id == "known" }
	tr := func(s string) string { return "x" + s }
	run := Run{Status: "accepted", Steps: []Step{{CommandID: "unknown"}}}
	if text := run.CurrentStep(title, tr); text != "" {
		t.Fatal(text)
	}
	run.Steps = []Step{{CommandID: "known", Status: "failed"}, {CommandID: "known", Status: "accepted"}, {CommandID: "unknown"}}
	if text := run.CurrentStep(title, tr); text != "x当前步骤：xTitle" {
		t.Fatal(text)
	}
	for _, status := range []string{"failed", "rejected"} {
		run.Steps[1].Status = status
		if text := run.CurrentStep(title, tr); text != "x失败步骤：xTitle" {
			t.Fatal(text)
		}
	}
	run.Status = "completed"
	if text := run.CurrentStep(title, tr); text != "" {
		t.Fatal(text)
	}
}
