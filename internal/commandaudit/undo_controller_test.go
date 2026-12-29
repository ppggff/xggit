package commandaudit

import (
	"fmt"
	"strings"
	"testing"
)

// Samples deliberately avoid the names of the application's local
// variables. The type of the mounted value determines who may install it.
func TestUndoStateHasOnlyItsPublishers(t *testing.T) {
	samples := []struct{ source, reason string }{
		{"v.stack = State{}", "replaces undo state"},
		{"other := v; other.stack = State{}", "replaces undo state"},
		{"*ptr = State{}", "replaces undo state"},
		{"_ = &v.stack", "shares undo state"},
		{"v.stack.Push()", "by Push"},
		{"v.stack.PrepareMove()", "by PrepareMove"},
		{"v.stack.Effect()", "by Effect"},
		{"v.stack.ReplayCurrent()", "by ReplayCurrent"},
		{"v.queue.Moving()", "by Moving"},
		{"v.queue.Advance()", "by Advance"},
		{"v.queue.Staged()", "by Staged"},
		{"v.queue.Link()", "by Link"},
		{"f := v.stack.Move; f()", "by Move"},
		{"x := &v.stack; x.Seal()", "by Seal"},
		{"v.stack.Linked()", "by Linked"},
		{"v.stack.Normalized()", "by Normalized"},
		{"v.stack.Summary()", ""},
	}
	var body strings.Builder
	body.WriteString(`package app
 import inv "xggit/internal/feature/undo"
 type State = inv.State
 type session struct{stack State;queue inv.Queue}
`)
	for i, sample := range samples {
		fmt.Fprintf(&body, "func quiet%d(v *session,ptr *State){%s}\n", i, sample.source)
	}
	var r Report
	checkFeatureControllers(&r, loadControllers(t, map[string]string{
		"internal/feature/undo/state.go": `package undo
 type State struct{}
 func (*State) Summary(){}
 func (*State) Push(){}
 func (*State) Move(){}
 func (*State) Linked(){}
 func (*State) Normalized(){}
 func (*State) Seal(){}`,
		"internal/app/helper.go": body.String(),
	}))
	matched := 0
	for i, sample := range samples {
		owner := fmt.Sprintf(": app/helper.go:quiet%d", i)
		var issues []string
		for _, issue := range r.Violations {
			if strings.HasSuffix(issue, owner) {
				issues = append(issues, issue)
				matched++
			}
		}
		found := strings.Join(issues, "\n")
		if sample.reason == "" && found != "" || !strings.Contains(found, sample.reason) {
			t.Errorf("%s: %s", sample.source, found)
		}
	}
	if matched != len(r.Violations) {
		t.Error("unexpected violation outside the sample functions", r.Violations)
	}
}

func TestUndoHandlersCannotBeCalledByUnrelatedCode(t *testing.T) {
	for _, body := range []string{
		"func helper(){f:=a.commitInverse; _=f}",
		"func helper(){v.plan.applyInverse(a,e,v)}",
		"func helper(){v.action.prepareInverse(a,v)}",
		"func helper(){a.beginUndoReplay(v)}",
		"func helper(){_ = coordinateUndo[Host]}",
		"func helper(){s.undoRun.current=v}",
		"func helper(){p:=&s.undoRun.busy;_=p}",
		"func helper(){s.undoRun.generation++}",
		"func helper(){s.undoRun.progress=s.undoRun.progress.Begin()}",
		"func helper(){p:=&s.undoRun.progress;_=p}",
		"func applyUndoReplay(){s.undoRun.progress=other.undoRun.progress}",
		"func prepareUndoMove(){s.undoRun.progress=s.undoRun.progress.Begin()}",
	} {
		root := t.TempDir()
		writeSource(t, root, "undo_commands.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(r.Violations, "\n"), "inverse") {
			t.Error("unguarded", body)
		}
	}
}

func TestInverseRegistryIsBuiltOnceAndQueriedInPlace(t *testing.T) {
	for _, body := range []string{
		"var copied = inverseRegistry",
		"var publish = registerInverses",
		"func helper(){inverseRegistry=other}",
		"func helper(){swap(&inverseRegistry)}",
		"func helper(){lookup:=inverseRegistry.Lookup; _=lookup}",
		"func helper(){inverseRegistry.Lookup(kind)}",
		"func helper(){inverseRegistry.CommandPolicy(id)}",
		"func helper(){inverseRegistry.AcceptsCommand(id)}",
		"func helper(){registerInverses(list)}",
	} {
		root := t.TempDir()
		writeSource(t, root, "undo_commands.go", fixture+"\n"+body)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(r.Violations, "\n"), "inverse registry") {
			t.Error("unguarded", body)
		}
	}
}
