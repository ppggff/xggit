package cmdexec

import (
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

func TestReadReuseProjectsOnlyAKernelAcceptedDependency(t *testing.T) {
	binding := gitread.NewBinding(gitread.Executor{Executable: "/fixture/git"})
	owner := cmdkernel.Owner{SourceID: "source", RepoIdentity: "repo", Worktree: "/work", PageID: "page"}
	newRead := func(id string) *Execution {
		result := Result{RequestID: id, CommandID: "read"}
		k, err := StartKernel(result, cmdkernel.Start{Binding: binding, Target: cmdkernel.Target{Owner: owner}, Guard: cmdkernel.Guard{Owner: owner, SourceEpoch: 1, PageIncarnation: 9}})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { k.Cancel("cleanup", "done") })
		return New(result, k, &backgroundIntent{})
	}
	producer, consumer := newRead("producer"), newRead("consumer")
	if _, err := ReuseRead(consumer, producer, "/work"); err == nil || len(consumer.Result.Tasks) != 0 {
		t.Fatal("unsealed producer created a task")
	}
	_, err := producer.Kernel.BeginTask("detail", producer.Kernel.Guard, true)
	if err != nil {
		t.Fatal(err)
	}
	producer.Kernel.FinishBody(nil)
	task, err := ReuseRead(consumer, producer, "/work")
	if err != nil || len(consumer.Result.Tasks) != 1 {
		t.Fatal(task, err)
	}
	v := consumer.Result.Tasks[0]
	if task == 0 || task != v.ExecutionTaskID || v.ExecutionID != "consumer" || v.ReusedExecutionID != "producer" || v.Kind != "reused-read" || v.Status != "running" || v.Location != "/work" || v.SourceID != "source" || v.Binding == nil || *v.Binding != binding.Info() {
		t.Fatal(v)
	}
	if _, err := ReuseRead(consumer, producer, "/work"); err == nil || len(consumer.Result.Tasks) != 1 {
		t.Fatal("duplicate reuse")
	}
}
