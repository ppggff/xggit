package logs

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/diagnostic"
	"xggit/internal/feature"
)

func TestPreparingToReadStartsNothing(t *testing.T) {
	h := fixture(t)
	l := &h.engine
	l.State = l.State.Closed()
	l.State.console.Query = "kept"
	before := l.Console()
	v, _, err := h.prepare(openCommand, `{}`)
	if err != nil {
		t.Fatal(err)
	}
	r := v.(*reading)
	if r.store != h.store || !r.valid() || r.plan.After.Query != "kept" || r.plan.After.Epoch != before.Epoch+1 || !r.plan.After.Open || l.Console() != before || len(h.work) != 0 || l.task.Busy || l.follow.Busy {
		t.Fatal("preparing changed or started something", r.plan)
	}
}

func TestReadingBelongsToItsStoreAndConsole(t *testing.T) {
	other := diagnostic.New()
	t.Cleanup(func() { other.Close(context.Background()) })
	for name, change := range map[string]func(h *fakeHost){
		"console": (*fakeHost).replace,
		"closed":  func(h *fakeHost) { h.engine.State = h.engine.State.Closed() },
		"store":   func(h *fakeHost) { h.store = other },
		"policy": func(h *fakeHost) {
			c := h.store.Config()
			c.Days++
			h.store.Configure(c)
		},
		"task":    func(h *fakeHost) { h.engine.task.Seq++ },
		"closing": func(h *fakeHost) { h.closing = true },
	} {
		h := fixture(t)
		v, e, err := h.prepare(refreshCommand, `{}`)
		if err != nil {
			t.Fatal(name, err)
		}
		change(h)
		if v.Apply(h, e) == nil || len(h.work) != 0 {
			t.Fatal("read for another target:", name)
		}
		h = fixture(t)
		e = h.run(t, refreshCommand, `{}`)
		publish := h.next(t)
		change(h)
		before := h.engine.content.version
		publish()
		if h.engine.content.version != before || len(h.kinds(e)) != 0 {
			t.Fatal("showed the reading of another target:", name)
		}
	}
}

func TestOpeningReadsTheWholeStore(t *testing.T) {
	h := fixture(t)
	l := &h.engine
	*l = Engine{}
	h.store.StartDisk(t.TempDir())
	_, finish := h.store.Begin(t.Context(), "", "git", "log")
	finish("ok", 0)
	e := h.run(t, openCommand, `{}`)
	if !l.State.Open() || !l.Console().Follow || !l.watching(h, l.watch) || !reflect.DeepEqual(h.raised, []bool{false}) || !h.result.Data.(ReadResult).Opened {
		t.Fatal("not open", l.Console(), h.raised)
	}
	h.next(t)()
	if r := h.result.Data.(ReadResult); !r.Refreshed || !r.Complete || r.Records != 1 || r.StoreRun != h.store.Run() || !reflect.DeepEqual(h.kinds(e), []string{"log.console.opened", "log.snapshot.loaded"}) {
		t.Fatal(r, h.kinds(e))
	}
	// Only the first opening decides to follow what is new.
	h.run(t, "diagnostics.follow", `{"enabled":false}`)
	h.run(t, closeCommand, `{}`)
	h.run(t, openCommand, `{}`)
	if l.Console().Follow {
		t.Fatal("opening again forgot that following was switched off")
	}
}

func TestLinkedOpeningShowsOneOperation(t *testing.T) {
	h := fixture(t)
	l := &h.engine
	h.run(t, "diagnostics.filter", `{"query":"stale","source":"current","result":"running"}`)
	l.follow = cmdexec.Slot{Busy: true, Seq: 5}
	v, err := OpenLinked(h, "action-A", h.key("1"))
	if err != nil {
		t.Fatal(err)
	}
	e := h.execution(t, "operations.diagnostics", v)
	if err := v.Apply(h, e); err != nil {
		t.Fatal(err)
	}
	c := l.Console()
	if c.Query != "" || c.Source != "all" || c.Result != "all" || !c.FromOperations || c.Action != "action-A" || c.Task != h.key("1") || !reflect.DeepEqual(h.raised, []bool{true}) || !reflect.DeepEqual(h.kinds(e), []string{"operations.diagnostics.opened"}) {
		t.Fatal(c, h.raised, h.kinds(e))
	}
	if l.follow.Busy {
		t.Fatal("two readings run at once")
	}
	effect := e.Kernel.Snapshot().Receipts[0].Effects[0]
	if before, after := feature.PanelFact.In(effect.Before), feature.PanelFact.In(effect.After); before == nil || !before.Visible || after == nil || after.Selected != "action-A" {
		t.Fatal("the history does not learn what it opened", before, after)
	}
	if _, err := OpenLinked(h, "", ""); err == nil {
		t.Fatal("linked to no operation")
	}
}

func TestReadingWithoutTheArchiveShowsMemory(t *testing.T) {
	h := fixture(t)
	l := &h.engine
	dir := t.TempDir()
	h.store.StartDisk(dir)
	if _, err := h.store.Archive(t.Context()); err != nil {
		t.Fatal(err)
	}
	_, finish := h.store.Begin(t.Context(), "", "git", "log")
	finish("ok", 0)
	if err := os.Mkdir(filepath.Join(dir, "read-1.jsonl"), 0700); err != nil {
		t.Fatal(err)
	}
	e := h.run(t, refreshCommand, `{}`)
	h.next(t)()
	if r := h.result.Data.(ReadResult); r.Complete || !r.Refreshed || r.Records == 0 || h.result.Error == nil || h.result.Error.Code != "log_read_failed" || l.content.complete || l.content.failure != "archive-read-failed" || !reflect.DeepEqual(h.kinds(e), []string{"log.snapshot.partial"}) {
		t.Fatal(r, h.result.Error, h.kinds(e))
	}
}

func TestResumeRunsNoCommand(t *testing.T) {
	h := fixture(t)
	l := &h.engine
	l.State.console.Detail.Open, l.State.console.Detail.Key = true, h.key("1")
	_, finish := h.store.Begin(t.Context(), "", "git", "log")
	finish("ok", 0)
	for name, set := range map[string]func(){
		"closed": func() { l.State.console.Open = false }, "closing": func() { h.closing = true },
		"busy": func() { h.env.Busy = true }, "no window": func() { h.env.Window = false },
	} {
		state, env := l.State, h.env
		set()
		if l.Resume(h); len(h.work) != 0 || l.watch != nil {
			t.Fatal("read although", name)
		}
		l.State, h.env, h.closing = state, env, false
	}
	l.follow = cmdexec.Slot{Busy: true, Seq: 3}
	l.record = record{}
	l.Resume(h)
	if !l.task.Busy || l.follow.Busy || l.task.Command != nil || !l.watching(h, l.watch) {
		t.Fatal("did not start to read")
	}
	h.next(t)()
	if len(l.content.entries) != 1 || !l.record.loaded || l.record.entry.Operation != "log" {
		t.Fatal("the restored record was not opened", l.content.entries, l.record)
	}
	l.Resume(h)
	late, before := h.next(t), l.content.version
	h.replace()
	if late(); l.content.version != before {
		t.Fatal("a late reading replaced another console")
	}
}

// during runs once while an archive is read.
type during struct {
	context.Context
	do func()
}

func (d *during) Done() <-chan struct{} {
	if do := d.do; do != nil {
		d.do = nil
		do()
	}
	return d.Context.Done()
}

func TestReadingNoticesWhatTheArchiveMissed(t *testing.T) {
	store := diagnostic.New()
	t.Cleanup(func() { store.Close(context.Background()) })
	store.StartDisk(t.TempDir())
	if v, err := read(t.Context(), store); err != nil || v.dirty {
		t.Fatal("a quiet store was not read completely", err)
	}
	for name, change := range map[string]func(){
		"record": func() { _, finish := store.Begin(context.Background(), "", "git", "log"); finish("ok", 0) },
		"policy": func() { c := store.Config(); c.Days++; store.Configure(c) },
	} {
		if v, err := read(&during{t.Context(), change}, store); err != nil || !v.dirty {
			t.Fatal("missed a new", name, err)
		}
	}
}
