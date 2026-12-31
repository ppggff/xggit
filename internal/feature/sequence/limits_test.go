package sequence

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"
	"time"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
)

func TestInvalidRecordsStayOutOfTheWorkspace(t *testing.T) {
	big := strings.Repeat("a", 4097)
	many := func(v *Run) {
		v.Steps = make([]Step, 321)
		for i := range v.Steps {
			v.Steps[i].Status = "completed"
		}
	}
	invalid := []func(*Run){
		func(v *Run) { v.RequestID = " " }, func(v *Run) { v.DefinitionID = "x" }, func(v *Run) { v.Revision = 0 },
		func(v *Run) { v.Name = big }, func(v *Run) { v.Started = time.Time{} }, many,
		func(v *Run) {
			for i := 0; i < 129; i++ {
				v.Definitions["user."+strconv.Itoa(i)] = 1
			}
		},
		func(v *Run) { v.Total = 0 }, func(v *Run) { v.Total = 65 }, func(v *Run) { v.Completed = -1 }, func(v *Run) { v.Completed = 2 },
		func(v *Run) { v.Mode = "?" }, func(v *Run) { v.Status = "?" }, func(v *Run) { v.Started = time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC) },
		func(v *Run) { v.Cause = strings.Repeat("a", 256<<10) },
		func(v *Run) { v.Error = &cmdkernel.Error{Code: big} }, func(v *Run) { v.Error = &cmdkernel.Error{Message: big} },
		func(v *Run) { v.Definitions["other"] = 1 }, func(v *Run) { v.Definitions["user.b"] = 0 },
		func(v *Run) { v.Steps[0].StepID = big }, func(v *Run) { v.Steps[0].RequestID = big }, func(v *Run) { v.Steps[0].CommandID = big }, func(v *Run) { v.Steps[0].ParentID = big },
		func(v *Run) { v.Steps[0].Status = "?" }, func(v *Run) { v.Steps[0].Outputs["extra"] = "no" }, func(v *Run) { v.Steps[0].Outputs["path"] = big },
	}
	for i, change := range invalid {
		v := runForTest("a")
		change(&v)
		if ValidRun(v) {
			t.Errorf("bad run %d", i)
		}
	}
	v := runForTest("a")
	v.Status = "failed"
	v.Steps[0].Status = "completed"
	v.Error = &cmdkernel.Error{Message: "failed"}
	if !ValidRun(v) {
		t.Fatal("rejected bounded error")
	}
	s := Restore([]Run{v}, func(k string) string { return k })
	if r, ok := s.Result("a"); !ok || r.Status != "failed" || r.Steps[0].Status != "completed" {
		t.Fatal(r)
	}
}
func TestTruncationDoesNotChangeTheInput(t *testing.T) {
	v := runForTest("a")
	long := strings.Repeat("測", 60)
	v.Error = &cmdkernel.Error{Message: long}
	v.Steps[0].Error = &cmdkernel.Error{Message: long}
	saved := (Summary{Runs: []Run{v}}).Save()
	short := strings.Repeat("測", 32) + "…"
	if len(saved) != 1 || !saved[0].DetailsOmitted || saved[0].Error.Message != short || saved[0].Steps[0].Error.Message != short || saved[0].Steps[0].Outputs["path"] != "first" || v.Error.Message != long || v.Steps[0].Error.Message != long {
		t.Fatal(saved, v)
	}
	v.Error.Message = "x"
	v.Steps[0].Error.Message = "y"
	if tiny := SavedRun(v); tiny.DetailsOmitted || tiny.Error.Message != "x" || tiny.Steps[0].Error.Message != "y" {
		t.Fatal(tiny)
	}
	v.Steps[0].Outputs["path"] = strings.Repeat("p", 256<<10)
	if r := SavedRun(v); !r.DetailsOmitted || r.Steps[0].Outputs != nil || v.Steps[0].Outputs == nil {
		t.Fatal("budget")
	}
	v.Steps[0].Outputs = nil
	if r := Restore([]Run{v}, func(k string) string { return k }); r.history[0].Steps[0].Status != "interrupted" {
		t.Fatal("lost step")
	}
}

func TestDependencyRevisionsAndBudget(t *testing.T) {
	def := func(n int) *commandschema.Definition {
		return &commandschema.Definition{ID: "user." + strconv.Itoa(n), Version: 1, Kind: "composite", Name: "a"}
	}
	step := func(id, cmd string) commandschema.Step {
		return commandschema.Step{ID: id, Command: cmd, Version: 1, Arguments: json.RawMessage("{}")}
	}
	a, b := def(0), def(1)
	a.Steps = []commandschema.Step{step("a", b.ID), step("b", b.ID)}
	b.Steps = []commandschema.Step{step("a", "leaf"), step("b", "leaf")}
	reg := commandschema.Registry{Lookup: func(id string) (commandschema.Spec, bool) { return commandschema.Spec{Version: 1}, id == "leaf" }, Exists: func(id string) bool { return id == "leaf" }}
	count := 0
	lookup := func(id string) *commandschema.Definition {
		if id == a.ID {
			return a
		}
		if id == b.ID {
			count++
			return b
		}
		return nil
	}
	plan, err := Freeze(a.ID, reg, lookup, 2)
	if err != nil || count != 1 || plan.Leaves(a.ID) != 4 || plan.Count() != 4 {
		t.Fatal(count, err, plan)
	}
	a.Undo = "group"
	if _, err := Freeze(a.ID, commandschema.Registry{Lookup: func(string) (commandschema.Spec, bool) { return commandschema.Spec{Reversible: true}, false }, Exists: reg.Exists}, lookup, 4); err == nil {
		t.Fatal("unknown command")
	}
	a.Undo = ""
	a.Steps[0].Version = 9
	if _, err := Freeze(a.ID, reg, lookup, 2); err == nil || !strings.Contains(err.Error(), "引用命令版本不兼容") {
		t.Fatal(err)
	}
	b.Steps[0].Command = "missing"
	if _, err := Freeze(a.ID, reg, lookup, 2); err == nil || err.Error() != "引用定义不可用" {
		t.Fatal(err)
	}
	maxDepth := 0
	_, err = Freeze(a.ID, reg, func(id string) *commandschema.Definition {
		n, _ := strconv.Atoi(id[len("user."):])
		maxDepth = max(maxDepth, n+1)
		d := def(n)
		if n >= 8 {
			return nil
		}
		d.Steps = []commandschema.Step{step("a", def(n+1).ID)}
		return d
	}, 2)
	if err == nil || err.Error() != "引用深度超过 8 层" || maxDepth != 8 {
		t.Fatal(maxDepth, err)
	}
}
func TestOptionalArgumentsAndInvalidInputs(t *testing.T) {
	d := &commandschema.Definition{Parameters: []commandschema.Input{{Name: "x", Type: "boolean"}}}
	if v, e := Inputs(d, nil); e != nil || len(v) != 0 {
		t.Fatal(e, v)
	}
	for _, bad := range []string{"null", `{"x":true,"x":false}`, `{"another":"v"}`, strings.Repeat(" ", 16<<10) + "{}"} {
		if _, err := Inputs(d, []byte(bad)); err == nil {
			t.Error(len(bad))
		}
	}
	if _, e := Arguments(nil, nil, commandschema.Step{Arguments: json.RawMessage("[")}); e == nil {
		t.Fatal("invalid fixed arguments")
	}
	if _, e := Arguments(nil, nil, commandschema.Step{Arguments: json.RawMessage("{}"), Bindings: []commandschema.Binding{{Step: "notrun", Source: "step"}}}); e == nil {
		t.Fatal("missing step")
	}
}

func TestOnlyRunningStepsBecomeInterrupted(t *testing.T) {
	v := runForTest("a")
	v.Steps = append(v.Steps, Step{Status: "completed"})
	history := Restore([]Run{v}, func(key string) string { return key })
	r, ok := history.Result("a")
	if !ok || r.Steps[0].Status != "interrupted" || r.Steps[1].Status != "completed" {
		t.Fatal(r)
	}
	_, err := Inputs(&commandschema.Definition{}, []byte(`{"q":false}`))
	if err == nil || err.Error() != "未知参数：q" {
		t.Fatal(err)
	}
	_, err = Inputs(&commandschema.Definition{}, []byte("null"))
	if err == nil || err.Error() != "定义需要 JSON 对象" {
		t.Fatal(err)
	}
}
func TestEveryReferencedChildIsFrozen(t *testing.T) {
	leaf := "installed"
	reg := commandschema.Registry{Lookup: func(s string) (commandschema.Spec, bool) { return commandschema.Spec{Version: 1}, s == leaf }, Exists: func(s string) bool { return s == leaf }}
	children := map[string]*commandschema.Definition{}
	for _, id := range []string{"user.a", "user.b", "user.c"} {
		children[id] = &commandschema.Definition{ID: id, Kind: "preset", Name: id, Version: 1, Steps: []commandschema.Step{{ID: "one", Command: leaf, Version: 1, Arguments: json.RawMessage("{}")}}}
	}
	root := children["user.a"]
	root.Kind = "composite"
	root.Steps[0].Command = "user.b"
	root.Steps = append(root.Steps, commandschema.Step{ID: "two", Command: "user.c", Version: 1, Arguments: json.RawMessage("{}")})
	p, err := Freeze(root.ID, reg, func(id string) *commandschema.Definition { return children[id] }, 50)
	if err != nil || p.Definition("user.c") == nil {
		t.Fatal(p, err)
	}
}
