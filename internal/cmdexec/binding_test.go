package cmdexec

import (
	"errors"
	"testing"
	"xggit/internal/gitread"
)

func TestSequenceBindingIsLazyAndReusedWithinSource(t *testing.T) {
	want := gitread.Executor{Executable: "selected"}
	source := CaptureSource(want)
	if ex, b, err := source.Acquire(func(gitread.Executor) (*gitread.Binding, error) { return nil, errors.New("failed") }); err == nil || ex != nil || b != nil {
		t.Fatal(ex, b, err)
	}
	ex, b, err := source.Acquire(func(got gitread.Executor) (*gitread.Binding, error) {
		if got != want {
			t.Fatal(got)
		}
		return gitread.NewBinding(got), nil
	})
	if err != nil || ex == nil || *ex != want || b == nil || b.Executor() != want {
		t.Fatal(ex, b, err)
	}
	next, reused, err := source.Acquire(nil)
	if err != nil || next != ex || reused != b {
		t.Fatal(next, reused, err)
	}
}

func TestTaskBindingsKeepReplayAndSelectionSourcePriority(t *testing.T) {
	ex := func(name string) gitread.Executor { return gitread.Executor{Executable: name} }
	bind := func(name string) *gitread.Binding { return gitread.NewBinding(ex(name)) }
	v := TaskBindings{Replay: bind("undo"), ReplaySource: "u", Selection: bind("selection"), SelectionSource: "s", Reading: bind("reading")}
	explicit := ex("explicit")
	check := func(program, source string) {
		t.Helper()
		got, b, id, err := v.Resolve(ex("base"), &explicit, "current", func(executor gitread.Executor) (*gitread.Binding, error) {
			if program != "explicit" {
				t.Fatal("rebound an existing task")
			}
			return gitread.NewBinding(executor), nil
		})
		if err != nil || got != ex(program) || id != source || b.Executor() != got {
			t.Fatal(got, id, err)
		}
	}
	check("undo", "u")
	v.Replay = nil
	check("selection", "s")
	v.Selection = nil
	check("reading", "current")
	v.Reading = nil
	check("explicit", "current")
	got, b, id, err := v.Resolve(ex("base"), nil, "current", func(gitread.Executor) (*gitread.Binding, error) { return nil, errors.New("failed") })
	if err == nil || b != nil || got != ex("base") || id != "current" {
		t.Fatal(got, b, id, err)
	}
}
