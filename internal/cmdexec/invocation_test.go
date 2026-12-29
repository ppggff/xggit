package cmdexec

import (
	"errors"
	"testing"

	"xggit/internal/cmdkernel"
)

type backgroundIntent struct{}

func (backgroundIntent) TaskGuard(uint64) cmdkernel.Guard { return cmdkernel.Guard{} }
func (backgroundIntent) Transient() bool                  { return true }

func TestRequestAdmissionRefusesInProtocolOrder(t *testing.T) {
	r := Result{Version: 1, BeforeToken: cmdkernel.StateToken{Run: "run", Revision: 4}}
	other := cmdkernel.StateToken{Run: "run", Revision: 3}
	yes, no := func() bool { return true }, func() bool { return false }
	for _, v := range []struct {
		version        int
		known, blocked func() bool
		code           string
	}{
		{2, nil, nil, "unsupported_schema"}, {1, no, nil, "unknown_command"}, {1, yes, yes, "unavailable"}, {1, yes, no, "stale_state"},
	} {
		if e := r.CheckRequest(v.version, &other, v.known, v.blocked); e == nil || e.Code != v.code {
			t.Fatal(v.code, e)
		}
	}
	if r.CheckRequest(1, &r.BeforeToken, yes, no) != nil || r.CheckRequest(1, nil, yes, no) != nil {
		t.Fatal("current or omitted token refused")
	}
	ctx := Origin("repo", "p", []string{"", "source", "other"}, func(s *string) (bool, string, string) { return *s != "", *s, "/path" })
	if ctx != (Context{Repository: "repo", PageID: "p", SourceID: "source", Worktree: "/path"}) {
		t.Fatal(ctx)
	}
}

func TestPreparedActionReleasesThenDrainsContinuations(t *testing.T) {
	if e, err := StartPrepared(Result{}, cmdkernel.Start{}, nil, nil); err == nil || e != nil {
		t.Fatal("accepted missing identity")
	}
	var order string
	e, err := StartPrepared(Result{RequestID: "1", CommandID: "read"}, cmdkernel.Start{}, func() { order += "release " }, func() any { return backgroundIntent{} })
	if err != nil || !e.HasReader() || !e.IsTransient() {
		t.Fatal(e, err)
	}
	known := func(s string) bool { return s == "read" }
	if ok, msg := ValidateTask(e, nil, known, func(owner *Execution) bool { return owner == e }); !ok || msg != "" {
		t.Fatal(ok, msg)
	}
	e.LocalReadCompletions = []func(){func() {
		order += "first "
		e.LocalReadCompletions = append(e.LocalReadCompletions, func() { order += "second " })
	}}
	var revision uint64
	CompleteAction(e, "", "", func() cmdkernel.StateToken {
		order += "token "
		revision++
		return cmdkernel.StateToken{Revision: revision}
	})
	if e.LocalReadCompletions != nil || e.Result.AfterToken.Revision != 2 || order != "token release first second token " || e.Kernel.Running() {
		t.Fatal(order, e.Result)
	}
}
func TestTaskRefusalsAndContentFailurePreserveOriginalError(t *testing.T) {
	if ok, msg := ValidateTask(nil, nil, nil, nil); !ok || msg != "" {
		t.Fatal("independent work", ok, msg)
	}
	if ok, msg := ValidateTask(nil, &Task{}, nil, nil); ok || msg == "" {
		t.Fatal("unowned parent", ok, msg)
	}
	create := func() *Execution {
		e, err := StartPrepared(Result{RequestID: "2", CommandID: "read"}, cmdkernel.Start{}, nil, func() any { return &struct{}{} })
		if err != nil || e.HasReader() || e.IsTransient() {
			t.Fatal(e, err)
		}
		return e
	}
	e := create()
	if ok, msg := ValidateTask(e, nil, func(string) bool { return true }, func(*Execution) bool { return false }); ok || msg != "" || e.Result.Error.Code != "missing_task_contract" {
		t.Fatal(ok, msg, e.Result)
	}
	e.Kernel.FinishBody(nil)
	e = create()
	task := &Task{Execution: e, Generation: 4, Slot: &Slot{Seq: 4, Result: "input_blocked"}}
	ContentFailure(e, task, nil)
	ContentFailure(e, task, errors.New("ignored"))
	if task.Override != "" || e.Result.Error != nil {
		t.Fatal("blocked input was settled twice")
	}
	task.Slot.Seq++
	ContentFailure(e, task, errors.New("original"))
	ContentFailure(e, nil, errors.New("again"))
	CompleteAction(e, "before", "changed", func() cmdkernel.StateToken { return cmdkernel.StateToken{} })
	if task.Override != "content-error" || e.Result.Error.Code != "content_read_failed" || e.Result.Error.Message != "original" {
		t.Fatal(task.Override, e.Result)
	}
	e = create()
	CompleteAction(e, "before", "changed", func() cmdkernel.StateToken { return cmdkernel.StateToken{} })
	if e.Result.Error.Code != "execution_failed" || e.Result.Error.Message != "changed" {
		t.Fatal(e.Result)
	}
}

func TestAdmitActionProtectsIdentityAndPreservesFirstError(t *testing.T) {
	begin := func(intent any) *Execution {
		e, err := StartPrepared(Result{RequestID: "one", CommandID: "apply"}, cmdkernel.Start{}, nil, func() any { return intent })
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	for _, e := range []*Execution{nil, {}, begin(nil), begin(&backgroundIntent{})} {
		if e != nil && e.Typed() {
			e.Observation = true
		}
		failure := AdmitAction(e, "one", "apply")
		if failure == nil || failure.Code != "missing_contract" || failure.Message != "命令缺少正式执行合同" {
			t.Fatal(failure)
		}
		if e != nil && e.Kernel != nil && e.Kernel.Running() {
			t.Fatal("incomplete local preparation remained active")
		}
	}
	e := begin(&backgroundIntent{})
	failure := AdmitAction(e, "other", "apply")
	if failure == nil || failure.Message != "正式准备返回了其它执行身份" || !e.Kernel.Running() {
		t.Fatal("foreign execution canceled", failure)
	}
	if AdmitAction(e, "one", "apply") != nil || !AppliedAction(e, nil) {
		t.Fatal("refused local execution")
	}
	if AppliedAction(e, errors.New("first")) || AppliedAction(e, nil) || AppliedAction(e, errors.New("later")) || e.Kernel.Result.Error.Message != "first" || e.Result.Error.Code != "execution_failed" {
		t.Fatal(e.Result.Error)
	}
	e.Kernel.FinishBody(nil)
}
