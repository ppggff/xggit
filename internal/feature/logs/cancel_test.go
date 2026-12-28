package logs

import (
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

func TestCancelRefusesTasksThatReplacedTheOriginalOnes(t *testing.T) {
	h := fixture(t)
	l := &h.engine
	w := l.own(h, h.store)
	l.task, l.follow = cmdexec.Slot{Busy: true, Seq: 4}, cmdexec.Slot{Busy: true, Seq: 9}
	for name, change := range map[string]func(){
		"task":    func() { l.task.Seq++ },
		"follow":  func() { l.follow.Seq++ },
		"ended":   func() { l.follow.Busy = false },
		"console": h.replace,
		"watch":   func() { l.watch = &watch{} },
		"closing": func() { h.closing = true },
	} {
		before, epoch := [2]cmdexec.Slot{l.task, l.follow}, l.State.console.Epoch
		v, e, err := h.prepare(cancelCommand, `{"target":"read","taskToken":"`+l.CancelToken(h, "read")+`"}`)
		if err != nil {
			t.Fatal(name, err)
		}
		change()
		after := [2]uint64{l.task.Seq, l.follow.Seq}
		if v.Apply(h, e) == nil || len(h.kinds(e)) != 0 || after != [2]uint64{l.task.Seq, l.follow.Seq} || !l.task.Busy || w.ctx.Err() != nil {
			t.Fatal("canceled what replaced its tasks:", name)
		}
		l.task, l.follow, l.watch, h.closing, l.State.console.Epoch = before[0], before[1], w, false, epoch
	}
	h.run(t, cancelCommand, `{"target":"read"}`)
	if l.task.Busy || l.follow.Busy || l.watch != nil || w.ctx.Err() == nil || w.store != nil {
		t.Fatal("the reading goes on")
	}
}

func TestCancelKeepsWhatItsCallbackStarted(t *testing.T) {
	h := fixture(t)
	l := &h.engine
	first := l.own(h, h.store)
	l.follow = cmdexec.Slot{Busy: true, Seq: 9}
	stopped := 0
	var second *watch
	l.task = cmdexec.Slot{Busy: true, Seq: 4, OnResult: func(error) {
		l.follow.Stop()
		l.follow = cmdexec.Slot{Busy: true, Seq: 10, Cancel: func() { stopped++ }}
		h.replace()
		second = l.own(h, h.store)
	}}
	e := h.run(t, cancelCommand, `{"target":"read"}`)
	if len(h.kinds(e)) != 2 || first.ctx.Err() == nil || stopped != 0 || !l.follow.Busy || l.follow.Seq != 10 || l.watch != second || second.ctx.Err() != nil {
		t.Fatal("ended the reading that replaced its own", h.kinds(e), stopped)
	}
}

// exporting starts a command that writes a file.
func (h *fakeHost) exporting(t *testing.T, id string) {
	t.Helper()
	k, err := cmdkernel.New(t.Context(), cmdkernel.Start{ExecutionID: "export", CommandID: id})
	if err != nil {
		t.Fatal(err)
	}
	h.exports = cmdexec.Slot{Busy: true, Seq: 3, Command: &cmdexec.Task{Done: true, Execution: cmdexec.New(cmdexec.Result{RequestID: "export", CommandID: id}, k, nil)}}
}

func TestCancelNamesOneScope(t *testing.T) {
	h := fixture(t)
	l := &h.engine
	h.exporting(t, "results.export")
	l.task = cmdexec.Slot{Busy: true, Seq: 4}
	if _, _, err := h.prepare(cancelCommand, `{"target":"export"}`); err == nil {
		t.Fatal("canceled the file of another command")
	}
	h.exporting(t, exportCommand)
	token := l.CancelToken(h, "export")
	h.exports.Seq++
	if _, _, err := h.prepare(cancelCommand, `{"target":"export","taskToken":"`+token+`"}`); err == nil {
		t.Fatal("canceled another export")
	}
	l.State = l.State.Closed()
	if _, _, err := h.prepare(cancelCommand, `{"target":"read"}`); err == nil {
		t.Fatal("canceled the reading of a closed console")
	}
	// Writing a file goes on without the console and can still be canceled.
	h.run(t, cancelCommand, `{"target":"export"}`)
	if h.exports.Busy || !l.task.Busy {
		t.Fatal("did not cancel the export alone")
	}
}

func TestCancellationInputBindsOnlyTheOriginalDiagnosticSlots(t *testing.T) {
	h := fixture(t)
	for _, slot := range []*cmdexec.Slot{&h.engine.task, &h.engine.follow} {
		args, ok := Cancellation(h, slot)
		if !ok || args.Target != "read" || args.TaskToken != h.engine.CancelToken(h, "read") {
			t.Fatal(args)
		}
	}
	h.exporting(t, "results.export")
	if _, ok := Cancellation(h, &h.exports); ok {
		t.Fatal("foreign export")
	}
	h.exporting(t, exportCommand)
	if args, ok := Cancellation(h, &h.exports); !ok || args.Target != "export" || args.TaskToken != h.engine.CancelToken(h, "export") {
		t.Fatal(args)
	}
	if _, ok := Cancellation(h, &cmdexec.Slot{Busy: true}); ok {
		t.Fatal("another command")
	}
}
