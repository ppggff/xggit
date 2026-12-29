package catalog

import (
	"errors"
	"slices"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func TestActivationSelectsFirstOwnerBeforeClosedReadings(t *testing.T) {
	ref := repocatalog.Reference{EntryID: "alpha", SourceID: "a-main"}
	sessions := LiveSessions[int]{All: slices.All([]int{1, 2, 3}), Reference: func(s int) (repocatalog.Reference, bool) { return ref, s > 1 }, Offline: func(int) bool { return false }}
	value, err := ActivationFor[int, string](sessions, ref, nil, nil, nil)
	if err != nil || value.Owner != 2 || value.Saved != nil {
		t.Fatal(value, err)
	}
	sessions.Offline = func(i int) bool { return i == 2 }
	copyValue := func(s string) (string, error) { return s + " copy", nil }
	value, err = ActivationFor(sessions, ref, func(int) string { return "offline" }, nil, copyValue)
	if err != nil || value.Owner != 0 || value.Placeholder != 2 || *value.Saved != "offline copy" {
		t.Fatal(value, err)
	}
	sessions.All = slices.All([]int{1})
	closed := func(repocatalog.Reference) (string, bool) { return "closed", true }
	value, err = ActivationFor(sessions, ref, nil, closed, copyValue)
	if err != nil || *value.Saved != "closed copy" {
		t.Fatal(value, err)
	}
	fail := errors.New("failed detach")
	if _, err := ActivationFor(sessions, ref, nil, closed, func(string) (string, error) { return "", fail }); err != fail {
		t.Fatal(err)
	}
	value, err = ActivationFor(sessions, ref, nil, func(repocatalog.Reference) (string, bool) { return "", false }, nil)
	if err != nil || value.Saved != nil || value.Owner != 0 || value.Placeholder != 0 {
		t.Fatal(value, err)
	}
	contains := func(i int) bool { return i > 0 }
	live := func(s, p int) bool { return s == 1 && p == 2 }
	if ActivationCurrent(false, 3, 1, 2, contains, func(int) bool { return false }, live) || !ActivationCurrent(true, 3, 1, 2, contains, nil, live) || ActivationCurrent(true, 0, 2, 1, contains, nil, live) {
		t.Fatal("identity changed")
	}
	store := newHost(t).engine.Store()
	if _, err := OpeningExecutor(store, ref, "/alpha", nil, false, nil); err == nil {
		t.Fatal("no window")
	}
	def := gitread.Executor{Executable: "default"}
	if got, err := OpeningExecutor(store, ref, "/alpha", &def, true, nil); err != nil || got.Executable != "default" {
		t.Fatal(got, err)
	}
	if _, err := OpeningExecutor(store, ref, "/alpha", nil, true, func(path string) (gitread.Executor, bool) { return def, false }); err == nil {
		t.Fatal("missing executor")
	}
}

func TestReloadRequiresOriginalTargetAndCompletedGeneration(t *testing.T) {
	ref := repocatalog.Reference{SourceID: "a"}
	sessions := LiveSessions[int]{All: slices.All([]int{1, 2, 3}), Reference: func(s int) (repocatalog.Reference, bool) { return ref, s > 1 }, Offline: func(i int) bool { return i == 2 }, UndoBusy: func(int) bool { return false }}
	current := func(s int) int { return s + 10 }
	bind := func(s, p int) int { return s + p }
	got, err := Reloads(sessions, ref, current, bind)
	if err != nil || !slices.Equal(got, []int{16}) {
		t.Fatal(got, err)
	}
	if _, err := Reloads(sessions, ref, func(int) int { return 0 }, bind); err == nil {
		t.Fatal("missing page")
	}
	sessions.UndoBusy = func(int) bool { return true }
	if _, err := Reloads(sessions, ref, current, bind); err == nil {
		t.Fatal("undo in progress")
	}
	q := gitread.Query{Text: "first"}
	check := ReloadCheck{Available: true, Selection: 2, Query: cmdkernel.Key(q)}
	guard := func() cmdkernel.Guard { return check.Guard }
	selection := func() uint64 { return 2 }
	query := func() gitread.Query { return q }
	if !check.Valid(guard, selection, query) {
		t.Fatal("live")
	}
	q.Text = "other"
	if check.Valid(guard, selection, query) {
		t.Fatal("stale query")
	}
	check.Prepared = true
	if !check.Valid(nil, nil, nil) {
		t.Fatal("installed")
	}
	check.Busy = true
	if check.Valid(nil, nil, nil) {
		t.Fatal("busy")
	}
	slot := &cmdexec.Slot{Seq: 1, Completed: true}
	task := &cmdexec.Task{Generation: 1}
	leases := map[*cmdexec.Slot]*cmdexec.Task{slot: task}
	if ReloadFinished(nil, nil) || ReloadFinished(leases, nil) || !ReloadFinished(leases, task) {
		t.Fatal("unsettled")
	}
	task.Done, task.Kernel = true, &cmdkernel.Task{}
	if ReloadFinished(leases, nil) {
		t.Fatal("missing status")
	}
	task.Kernel.State.Status = "ok"
	if !ReloadFinished(leases, nil) {
		t.Fatal("done")
	}
	slot.Seq++
	if ReloadFinished(leases, task) {
		t.Fatal("reused slot")
	}
}
