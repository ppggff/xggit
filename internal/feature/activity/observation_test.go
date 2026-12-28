package activity

import (
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

func TestJobStatesKeepOrderAndDetachLifecycle(t *testing.T) {
	kernel := &cmdkernel.Execution{}
	e := cmdexec.New(cmdexec.Result{RequestID: "request"}, kernel, nil)
	task := &cmdexec.Task{Execution: e, Kernel: &cmdkernel.Task{State: cmdkernel.TaskState{ID: 23}}}
	busy := &cmdexec.Slot{Command: task, Seq: 12, Busy: true, Binding: gitread.NewBinding(gitread.Executor{})}
	names := []string{"load", "follow", "history", "file-statistics"}
	value := feature.LifecycleSummary{Phase: "pending"}
	info := JobDetails{Page: "page", Slot: busy.Info(), Current: &value, Initial: &feature.LifecycleSummary{Phase: "initial"}}
	run := func() []JobState[int] {
		return JobStates(len(names), func(i int) (string, bool, bool) { return names[i], i < 2, i == 1 },
			func(i int) JobDetails {
				switch i {
				case -1:
					return JobDetails{Update: true, Slot: cmdexec.SlotInfo{Busy: true}}
				case 0:
					return JobDetails{}
				case 2:
					return info
				default:
					t.Fatal("hidden task", i)
					return JobDetails{}
				}
			}, func(i int) *int {
				if i != 2 {
					t.Fatal("wrong cancel", i)
				}
				return &i
			})
	}
	jobs := run()
	value.Phase = "changed"
	if len(jobs) != 3 || jobs[0].Name != "load" || jobs[1].Name != "updates" || jobs[1].Cancel != nil || jobs[2].Name != "history" || jobs[2].Lifecycle.Phase != "pending" || jobs[2].ExecutionID != "request" || jobs[2].ExecutionTaskID != 23 || jobs[2].Binding == nil || *jobs[2].Cancel != 2 || jobs[2].Owner != "page" {
		t.Fatal(jobs)
	}
	info.Current = nil
	info.Page = ""
	info.Repository = "repo"
	if got := run(); got[2].Lifecycle.Phase != "initial" || got[2].Owner != "repo" {
		t.Fatal(got)
	}
	names = nil
	if got := run(); len(got) != 1 || got[0].Name != "updates" {
		t.Fatal(got)
	}
}
