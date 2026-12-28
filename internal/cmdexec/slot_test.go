package cmdexec

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

func TestSlotReplacementDetachesWaitersBeforeCanceling(t *testing.T) {
	var j Slot
	first := j.Start("one", "fetch")
	if first != 1 || !j.Busy || j.Started.IsZero() || j.Location != "one" || j.Operation != "fetch" || j.Completed || j.Result != "running" {
		t.Fatal(j)
	}
	var order []string
	binding := &gitread.Binding{}
	j.BindRead(gitread.Executor{}, binding, "src", func() { order = append(order, "cancel") })
	if j.Binding != binding || j.SourceID != "src" {
		t.Fatal(j)
	}
	j.SignalCancel()
	if !j.Busy || j.Seq != first || !slices.Equal(order, []string{"cancel"}) {
		t.Fatal(j, order)
	}
	old := &Task{Done: true, Slot: &j}
	j.Command = old
	j.Observe(func(err error) {
		if err != context.Canceled || j.OnResult != nil || j.Seq != first {
			t.Fatal(j, err)
		}
		order = append(order, "owner")
	})
	j.AlsoObserve(func(err error) {
		if err != context.Canceled {
			t.Fatal(err)
		}
		order = append(order, "waiter")
	})
	j.ReportError("one")
	if !j.Busy || j.Err != "one" {
		t.Fatal(j)
	}
	next := j.Start("two", "read")
	if !slices.Equal(order, []string{"cancel", "owner", "waiter", "cancel"}) || old.Slot != nil || j.Command != nil || j.OnResult != nil || j.Err != "" || next != first+1 || next != j.Seq {
		t.Fatal(j, order)
	}
	j.Stop()
	if j.Busy || j.Result != "canceled" || j.Seq != next+1 {
		t.Fatal(j)
	}
	j.Reset()
	if !reflect.DeepEqual(j, Slot{Seq: next + 1}) {
		t.Fatal(j)
	}
}

func TestSlotReadAndPublicationHaveSeparateOutcomes(t *testing.T) {
	var j Slot
	seq := j.Start("repo", "read")
	task := &Task{}
	j.Command = task
	j.Observe(func(err error) {
		if err != nil || j.Busy || !j.Completed || j.OnResult != nil || j.Result != "ok" {
			t.Fatal(j, err)
		}
		j.SetOutcome("failed", j.Completed, "write")
	})
	if j.EndRead(nil) != task || j.Command != nil || j.Seq != seq {
		t.Fatal(j)
	}
	done := j.TakeObserver()
	if done == nil || j.TakeObserver() != nil {
		t.Fatal(j)
	}
	done(nil)
	if j.Result != "failed" || j.Err != "write" || !j.Completed {
		t.Fatal(j)
	}
	j.Invalidate("canceled")
	if j.Result != "canceled" || j.Completed || j.Err != "write" {
		t.Fatal(j)
	}
	j.Start("other", "read")
	j.AlsoObserve(func(err error) {
		if err != context.DeadlineExceeded {
			t.Fatal(err)
		}
		j.Start("next", "new")
	})
	j.EndRead(context.DeadlineExceeded)
	if j.Result != "timeout" || j.Completed || j.Busy {
		t.Fatal(j)
	}
	j.TakeObserver()(context.DeadlineExceeded)
	if j.Seq != seq+2 || !j.Busy || j.Result != "running" || j.Location != "next" {
		t.Fatal(j)
	}
}

// Root is also used to decide whether a formal cancellation is available.
func TestSlotRootTracksTaskAndCommand(t *testing.T) {
	j := Slot{Result: "ok"}
	j.Stop()
	if j.Result != "ok" {
		t.Fatal("idle stop relabeled success")
	}
	if _, ok := j.Root(); ok {
		t.Fatal("independent job has a command")
	}
	task := &Task{}
	j.Command = task
	if _, ok := j.Root(); ok {
		t.Fatal("task without a command")
	}
	e := &Execution{Result: Result{CommandID: "fetch", RequestID: "id"}}
	task.Execution = e
	check := func(ended, running bool) {
		t.Helper()
		if got, ok := j.Root(); !ok || got != (Root{CommandID: "fetch", RequestID: "id", Ended: ended, Running: running}) {
			t.Fatal(got, ok)
		}
	}
	task.Kernel = &cmdkernel.Task{}
	check(true, false)
	task.Kernel = nil
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e.Kernel = &cmdkernel.Execution{Ctx: ctx}
	e.Kernel.Result.Status = "accepted"
	check(true, false)
	task.Kernel = &cmdkernel.Task{}
	check(false, true)
	task.Done = true
	check(true, false)
	task.Done, task.Kernel.Done = false, true
	check(true, false)
	task.Kernel.Done = false
	e.Kernel.Result.Status = "failed"
	check(false, false)
	e.Kernel.Result.Status = "accepted"
	cancel()
	check(false, false)
}

func TestLoadStatusDoesNotTrackSubsequentTaskChanges(t *testing.T) {
	j := Slot{Seq: 3, Result: "failed", Err: "gone", Completed: true}
	v := j.LoadStatus()
	j = Slot{Busy: true, Seq: 4}
	if v != (LoadStatus{Seq: 3, Result: "failed", Err: "gone", Completed: true}) || j.LoadStatus() != (LoadStatus{Seq: 4, Busy: true}) {
		t.Fatal(v, j.LoadStatus())
	}
}
