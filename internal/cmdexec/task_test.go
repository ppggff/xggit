package cmdexec

import (
	"context"
	"reflect"
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

func TestTaskAdmissionKeepsOwnerGenerationAndBoundedHistory(t *testing.T) {
	newExecution := func() *Execution {
		k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: "root", CommandID: "read"})
		if err != nil {
			t.Fatal(err)
		}
		return New(Result{RequestID: "root"}, k, &struct{}{})
	}
	var none *Execution
	if none.TaskRejection(nil) != "" || none.TaskRejection(&Task{}) == "" || none.TaskRejection(&Task{Kernel: &cmdkernel.Task{}}) == "" || (&Execution{}).TaskRejection(nil) == "" {
		t.Fatal("independent or missing execution")
	}
	e := newExecution()
	if e.TaskRejection(nil) != "" {
		t.Fatal("new execution")
	}
	for _, mutate := range []func(*Execution){
		func(e *Execution) { e.Kernel = nil }, func(e *Execution) { e.Observation = true }, func(e *Execution) { e.intent = nil },
		func(e *Execution) { e.Kernel.Applying = true }, func(e *Execution) { e.Kernel.FinishBody(nil); e.Kernel.Sealed = false }, func(e *Execution) { e.Kernel.Sealed = true },
	} {
		v := newExecution()
		mutate(v)
		if v.TaskRejection(nil) == "" {
			t.Error("invalid root admitted")
		}
	}
	j := Slot{Location: "path", SourceID: "source", Binding: &gitread.Binding{}}
	parent, err := j.RegisterTask(e, nil, cmdkernel.Guard{}, "", "run", 7, 8)
	if err != nil || parent == nil || j.Command != parent || parent.Index != 0 || parent.Execution != e || parent.Slot != &j || parent.Generation != 8 || parent.Kind != "background" || len(e.Result.Tasks) != 1 || !parent.Kernel.State.Required {
		t.Fatal(parent, err)
	}
	state := e.Result.Tasks[0]
	binding := j.Binding.Info()
	if state.ExecutionID != "root" || state.ExecutionTaskID != parent.Kernel.State.ID || state.SourceID != "source" || state.Location != "path" || state.Run != "run" || state.ID != 7 || state.Kind != "background" || state.Generation != 8 || state.Status != "running" || !reflect.DeepEqual(state.Binding, &binding) {
		t.Fatal(state)
	}
	e.Kernel.FinishBody(nil)
	if e.TaskRejection(nil) == "" || e.TaskRejection(parent) != "" {
		t.Fatal("sealed owner")
	}
	for _, mutate := range []func(*Task){
		func(p *Task) { p.Execution = newExecution() }, func(p *Task) { p.Kernel = nil }, func(p *Task) { p.Kernel = &cmdkernel.Task{} },
		func(p *Task) { p.Done = true }, func(p *Task) { k := *p.Kernel; k.Done = true; p.Kernel = &k },
	} {
		bad := *parent
		mutate(&bad)
		if e.TaskRejection(&bad) == "" {
			t.Error("unrelated or finished parent")
		}
	}
	for i := 1; i <= 128; i++ {
		var child Slot
		task, err := child.RegisterTask(e, parent, cmdkernel.Guard{}, "child", "", 0, uint64(i))
		if err != nil || task.Kind != "child" || !task.Kernel.State.Required || child.Command != task {
			t.Fatal(i, err)
		}
		if i < 128 && (task.Index != i || e.Result.Tasks[i].Binding != nil) || i == 128 && task.Index != -1 {
			t.Error("snapshot bound", i, task.Index)
		}
		task.Finish("ok")
	}
	if len(e.Result.Tasks) != 128 || e.Result.OmittedTasks != 1 || !e.Kernel.Running() {
		t.Error("child progress")
	}
	parent.Finish("ok")
	if e.Kernel.Running() {
		t.Error("outstanding task")
	}
	blocked := newExecution()
	blocked.Kernel.EffectContract = &cmdkernel.ResultContract{}
	var empty Slot
	if next, err := empty.RegisterTask(blocked, nil, cmdkernel.Guard{}, "read", "", 0, 1); err == nil || next != nil || empty.Command != nil || len(blocked.Result.Tasks) != 0 {
		t.Fatal("failure left attached task")
	}
}
