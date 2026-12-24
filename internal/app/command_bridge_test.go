package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

func TestCommandBridgeVersionTokensAndIdentityWithoutLogging(t *testing.T) {
	a, s, p := operationFixture(t)
	a.prefs.OperationsDisabled = true
	a.actions.SetEnabled(false)
	r := a.ExecuteUICommand(a.pageCommandRequest("layout.panel", `{"panel":"sidebar","visible":false}`))
	if r.Status != "completed" || r.RequestID == "" || r.ActionID != "" || r.CommittedToken == nil || r.OriginContext.Repository != s.repo.Identity() || r.OriginContext.PageID != p.id {
		t.Fatal("missing independent identity/context or phase token", r)
	}
	committed := *r.CommittedToken
	a.pathInput = "unrelated later draft"
	one, ok := a.UICommandResult(r.RequestID)
	if !ok || one.AfterToken == committed || *one.CommittedToken != committed || one.Status != "completed" {
		t.Fatal("query token replaced commit-time token", one)
	}
	one.CommittedToken.Revision = 10000
	one.OriginContext.PageID = "mutated"
	e := a.commands.executions[r.RequestID]
	frozen := executionResult(e)
	e.Fail("late_error", "late failure")
	if !reflect.DeepEqual(frozen, executionResult(e)) || *executionResult(e).CommittedToken != committed || len(a.actions.Snapshot()) != 0 {
		t.Fatal("result alias or late error changed frozen execution")
	}
}

func TestCommandBridgeOutputValidationIsPureAndExecutionApplies(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.setCommandPanelResult(cmdexec.Result{Data: strings.Repeat("long output ", commandPreviewBytes)})
	if !a.commands.panel.outputLimited {
		t.Fatal("fixture not limited")
	}
	before := a.UIState().Token
	output := a.commands.panel.output
	_, err := a.resolveAuxiliary("commands.output", cmdexec.Args{Expanded: cmdexec.Bool(true)})
	if err != nil || a.commands.panel.outputExpanded || a.commands.panel.output != output || a.UIState().Token != before || len(a.commands.executions) != 0 {
		t.Fatal("target validation changed model", err)
	}
	r := a.ExecuteUICommand(a.pageCommandRequest("commands.output", `{"expanded":true}`))
	if r.Status != "completed" || !a.commands.panel.outputExpanded || r.CommittedToken == nil {
		t.Fatal("execution did not apply output change", r)
	}
	before = a.UIState().Token
	for _, query := range []UICommandRequest{commandRequest("ui.state", `{}`), commandRequest("ui.commands", `{}`), commandRequest("ui.result", fmt.Sprintf(`{"requestId":%q}`, r.RequestID))} {
		if got := a.ExecuteUICommand(query); got.Status != "completed" || a.UIState().Token != before || len(a.commands.executions) != 1 {
			t.Fatal("query altered model or created execution", got)
		}
	}
}

func TestRequiredSiblingCancellationClosesOriginalExecution(t *testing.T) {
	for _, outcome := range []string{"ok", "failure", "cancel"} {
		t.Run(outcome, func(t *testing.T) {
			a, _, p := operationFixture(t)
			e := testUICommandExecution(t, "sibling-fixture")
			a.commands.active = e
			first, second := cmdexec.Slot{Busy: true}, cmdexec.Slot{Busy: true}
			a.trackUICommandTask(a.commands.active, a.commands.activeTask, &first, "first", "", 0, 0)
			a.trackUICommandTask(a.commands.active, a.commands.activeTask, &second, "second", "", 0, 0)
			a.commands.active = nil
			e.Kernel.FinishBody(nil)
			before := p.draft.Text()
			first.Stop()
			if executionResult(e).Status != "canceled" || e.Kernel.Pending != 0 || !second.Command.Kernel.Done {
				t.Fatal("required cancellation did not seal the original root", executionResult(e).Status)
			}
			var err error
			if outcome == "failure" {
				err = errors.New("second failed")
			} else if outcome == "cancel" {
				err = context.Canceled
			}
			a.completeTask(&second, 0, func() { t.Error("late sibling applied after required cancellation") }, err, cmdkernel.DiscardCanceledRead)
			if executionResult(e).Status != "canceled" || p.draft.Text() != before {
				t.Fatal("late sibling changed terminal fact")
			}

			frozen := executionResult(e)
			a.completeTask(&first, 0, func() { t.Fatal("canceled sibling late apply") }, nil, cmdkernel.DiscardCanceledRead)
			if !reflect.DeepEqual(frozen, executionResult(e)) {
				t.Fatal("late sibling rewrote terminal result")
			}
		})
	}
}

func TestCommandBridgeWorkerIgnoringCancelCannotPublish(t *testing.T) {
	a, _, p := operationFixture(t)
	queue, _ := gitSettingQueue(t, a)
	e := testUICommandExecution(t, "ignored-cancel")
	a.commands.active = e
	started := make(chan struct{})
	a.taskNamed(&p.historyJob, p.repo.Location(), "ignored-cancel", func(ctx context.Context) (func(), error) {
		close(started)
		<-ctx.Done()
		return func() { t.Fatal("worker ignored cancellation and published") }, nil
	})
	a.commands.active = nil
	e.Kernel.FinishBody(nil)
	<-started
	p.historyJob.Cancel() // No seq bump: test the context boundary, not job.stop.
	select {
	case apply := <-queue:
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not acknowledge cancellation")
	}
	if executionResult(e).Status != "canceled" || p.historyJob.Busy || p.historyJob.Completed || p.historyJob.Result != "canceled" {
		t.Fatal(executionResult(e), p.historyJob)
	}
}

func TestCommandBridgeCancellationCleanupPreservesRacingFailure(t *testing.T) {
	a, _, _ := operationFixture(t)
	queue, _ := gitSettingQueue(t, a)
	e := testUICommandExecution(t, "updates.install")
	a.commands.active = e
	a.updates.installing = true
	a.runTask(a.commands.active, a.commands.activeTask, &a.updates.job, "", "install-update", taskResources{}, cmdkernel.SettleCanceledTransaction, func(ctx context.Context) (func(), error) {
		<-ctx.Done()
		// The transaction failed, then the user's cancel arrived while the
		// worker was loading its final state. Its cleanup must still publish.
		return func() { a.updates.installing = false }, errors.New("installation failed before cancel")
	})
	a.commands.active = nil
	e.Kernel.FinishBody(nil)
	// This synthetic bridge task exercises only the scheduler primitive. Public
	// updates.cancel intentionally rejects tasks without a formal update intent.
	a.updates.job.Cancel()
	select {
	case apply := <-queue:
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("transaction did not acknowledge cancel")
	}
	if a.updates.installing || a.updates.job.Busy || executionResult(e).Status != "failed" || !strings.Contains(a.updates.job.Err, "installation failed") {
		t.Fatal("racing cancel swallowed failed transaction cleanup", executionResult(e), a.updates.job)
	}
}

func TestCommandBridgeTaskIdentityAndGenerationStayWithProducer(t *testing.T) {
	a, _, p := operationFixture(t)
	queue, _ := gitSettingQueue(t, a)
	e := testUICommandExecution(t, "producer")
	a.commands.active = e
	a.taskNamed(&p.historyJob, p.repo.Location(), "first", func(ctx context.Context) (func(), error) {
		return func() {
			a.taskNamed(&p.fileJob, p.repo.Location(), "continuation", func(context.Context) (func(), error) {
				return func() { p.currentPath = "ready.go" }, nil
			})
		}, nil
	})
	a.commands.active = nil
	e.Kernel.FinishBody(nil)
	before := executionResult(e)
	jobState := a.UIState()
	var found bool
	for _, j := range jobState.Jobs {
		if j.Name == "history" && j.Owner == p.id {
			found = j.ExecutionID == e.Result.RequestID && j.ExecutionTaskID == before.Tasks[0].ExecutionTaskID
		}
	}
	if !found || before.Tasks[0].Location != p.repo.Location() || before.Tasks[0].Binding == nil {
		t.Fatal("missing live producer identity", jobState.Jobs, before)
	}
	// An unrelated command becomes current before this producer's callback.
	other := a.ExecuteUICommand(a.pageCommandRequest("layout.panel", `{"panel":"sidebar","visible":false}`))
	(<-queue)()
	if executionResult(e).Status != "accepted" || len(executionResult(e).Tasks) != 2 {
		t.Fatal("continuation did not keep the barrier", executionResult(e))
	}
	(<-queue)()
	v := executionResult(e)
	if v.Status != "completed" || v.CommittedToken != nil || p.currentPath != "ready.go" || len(v.Tasks) != 2 {
		t.Fatal(v, p.currentPath)
	}
	for _, task := range v.Tasks {
		if task.ExecutionID != e.Result.RequestID || task.ExecutionID == other.RequestID || task.ExecutionTaskID == 0 || task.Binding == nil {
			t.Fatal("continuation was attributed to active/unrelated command", task)
		}
	}
	v.Tasks[0].Binding.ConfigurationID = "mutated"
	if executionResult(e).Tasks[0].Binding.ConfigurationID == "mutated" {
		t.Fatal("task binding metadata aliases cached result")
	}
}

func TestCommandBridgeTaskDisplayBudgetDoesNotEndExecution(t *testing.T) {
	a, _, _ := operationFixture(t)
	e := testUICommandExecution(t, "many-tasks")
	a.commands.active = e
	jobs := make([]cmdexec.Slot, 140)
	for i := range jobs {
		jobs[i].Busy = true
		a.trackUICommandTask(a.commands.active, a.commands.activeTask, &jobs[i], "read", "", 0, 0)
	}
	a.commands.active = nil
	e.Kernel.FinishBody(nil)
	for i := range jobs[:139] {
		a.completeTask(&jobs[i], 0, nil, nil, cmdkernel.DiscardCanceledRead)
	}
	v := executionResult(e)
	if v.Status != "accepted" || len(v.Tasks) != 128 || v.OmittedTasks != 12 {
		t.Fatal("omitted task no longer mandatory", v)
	}
	a.completeTask(&jobs[139], 0, nil, nil, cmdkernel.DiscardCanceledRead)
	if executionResult(e).Status != "completed" {
		t.Fatal(executionResult(e))
	}
}

func TestCommandBridgeCloseFreezesExecutionBeforeLateCallbacks(t *testing.T) {
	a, _, p := operationFixture(t)
	e := testUICommandExecution(t, "closing")
	a.commands.executions = map[string]*cmdexec.Execution{e.Result.RequestID: e}
	a.commands.active = e
	p.historyJob.Busy, p.fileJob.Busy = true, true
	a.trackUICommandTask(a.commands.active, a.commands.activeTask, &p.historyJob, "history", "", 0, 0)
	a.trackUICommandTask(a.commands.active, a.commands.activeTask, &p.fileJob, "file", "", 0, 0)
	a.commands.active = nil
	e.Kernel.FinishBody(nil)
	a.closing = true
	a.cancelUICommands()
	frozen := executionResult(e)
	p.historyJob.Stop()
	p.fileJob.Stop()
	a.completeTask(&p.historyJob, 0, func() { t.Fatal("closed app published") }, nil, cmdkernel.DiscardCanceledRead)
	if frozen.Status != "canceled" || frozen.Error.Code != "app_closed" || frozen.Tasks[0].Status != "canceled" || !reflect.DeepEqual(frozen, executionResult(e)) {
		t.Fatal("shutdown did not freeze execution", frozen, executionResult(e))
	}
}

func TestCommandBridgeRestoreDoesNotSaveOrReplayExecution(t *testing.T) {
	a, _, _ := operationFixture(t)
	openTestPanel(t, a, "commands.open", cmdexec.Args{Target: "layout.panel"})
	a.commands.panel.values["visible"] = "false"
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}}
	e := testUICommandExecution(t, "pending-runtime-only")
	a.commands.executions = map[string]*cmdexec.Execution{e.Result.RequestID: e}
	a.commands.active = e
	j := cmdexec.Slot{Busy: true}
	a.trackUICommandTask(a.commands.active, a.commands.activeTask, &j, "pending-only", "", 0, 0)
	a.commands.active = nil
	e.Kernel.FinishBody(nil)
	data, err := a.workspaceSnapshot()
	if err != nil || strings.Contains(string(data), e.Result.RequestID) || strings.Contains(string(data), "pending-only") {
		t.Fatal("execution leaked into saved workspace", err)
	}
	var workspace workspaceState
	if err := json.Unmarshal(data, &workspace); err != nil {
		t.Fatal(err)
	}
	b, _, _ := operationFixture(t)
	b.restoreCommandPanel(workspace.Panels.Commands)
	if len(b.commands.executions) != 0 || b.prefs.SidebarHidden || b.commands.panel.values["visible"] != "false" || len(b.actions.Snapshot()) != 0 {
		t.Fatal("restoration resumed execution or submitted draft")
	}
}

func TestQueryObservationAndUnpreparedExecutionCannotOwnOrReplaceTasks(t *testing.T) {
	for _, observation := range []bool{false, true} {
		a, _, _ := operationFixture(t)
		e := testUICommandExecution(t, "query-fixture")
		e = cmdexec.New(e.Result, e.Kernel, nil)
		e.Observation = observation
		if observation && executionResult(e).Target != nil {
			t.Fatal("query observation claimed an action target")
		}
		a.commands.active = e
		j := cmdexec.Slot{Seq: 7, Busy: true}
		called := false
		a.runTask(a.commands.active, a.commands.activeTask, &j, "", "forbidden-query-task", taskResources{}, cmdkernel.DiscardCanceledRead, func(context.Context) (func(), error) { called = true; return nil, nil })
		if called || !j.Busy || j.Seq != 7 || len(e.Kernel.Result.Tasks) != 0 || e.Kernel.Result.Error == nil || e.Kernel.Result.Error.Code != "missing_task_contract" {
			t.Fatal("unprepared/query execution replaced job", observation)
		}
		if a.trackUICommandTask(a.commands.active, a.commands.activeTask, &j, "forbidden-query-task", "", 0, 7) {
			t.Fatal("direct registration accepted query/unprepared execution")
		}
		a.commands.active = nil
	}
}
