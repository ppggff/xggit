package versions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/gitread"
	"xggit/internal/navigationui"
	"xggit/internal/navigationview"
	"xggit/internal/stdwidgets"
)

type fakeRepository struct {
	choice  *Choice
	h       *fakeHost
	id      uint64
	source  Source
	missing bool
	page    uint64
	access  string
	slot    cmdexec.Slot
	commit  string
	files   []string
	err     error // of reading
	refused error // before reading
	read    []string
}

func (r *fakeRepository) ID() uint64            { return r.id }
func (r *fakeRepository) Front() bool           { return r.h.front == r }
func (r *fakeRepository) Available() bool       { return !r.missing }
func (r *fakeRepository) Source() Source        { return r.source }
func (r *fakeRepository) Is(name string) bool   { return name == r.source.Catalog }
func (r *fakeRepository) Name() string          { return "name" }
func (r *fakeRepository) Shown() string         { return "shown" }
func (r *fakeRepository) Slot() *cmdexec.Slot   { return &r.slot }
func (r *fakeRepository) Configuration() string { return r.access }
func (r *fakeRepository) Guard() cmdkernel.Guard {
	return cmdkernel.Guard{Owner: cmdkernel.Owner{RepoIdentity: r.source.Common, PageID: "page"}, SourceEpoch: r.id, PageIncarnation: r.page}
}
func (r *fakeRepository) Reader() (Reader, error) {
	return Reader{Location: "/location", Files: func(_ context.Context, revision string) (string, []gitread.File, error) {
		r.read = append(r.read, revision)
		var files []gitread.File
		for _, path := range r.files {
			files = append(files, gitread.File{Path: path, Mode: "100644"})
		}
		return r.commit, files, r.err
	}}, r.refused
}

type fakeHost struct {
	featuretest.Host
	c         Engine
	front     *fakeRepository
	open      []*fakeRepository
	reading   *navigationview.Reading
	windowed  bool
	selection string
	uncovered int
}

func (h *fakeHost) Versions() *Engine          { return &h.c }
func (h *fakeHost) HasWindow() bool            { return h.windowed }
func (h *fakeHost) Selection() string          { return h.selection }
func (h *fakeHost) Uncover(*cmdexec.Execution) { h.uncovered++ }
func (h *fakeHost) Front() (Repository, bool)  { return h.front, h.front != nil }
func (h *fakeHost) Reading(scene string) (navigationview.Reading, bool) {
	if h.reading == nil || scene != h.c.scene(h) {
		return navigationview.Reading{}, false
	}
	return *h.reading, true
}
func (h *fakeHost) Repository(id uint64) (Repository, bool) {
	for _, r := range h.open {
		if r.id == id {
			return r, true
		}
	}
	return nil, false
}

type fixture struct {
	*fakeHost
	featuretest.Commands[Host]
	t *testing.T
}

func start(t *testing.T) fixture {
	h := &fakeHost{windowed: true, selection: "1:1"}
	for i, name := range []string{"one", "two"} {
		h.open = append(h.open, &fakeRepository{h: h, id: uint64(i + 1), page: 7, source: Source{"/" + name + ".git", "/" + name, name}, commit: strings.Repeat("a", 40), files: []string{"docs/readme.md", "src/main.go", "src/main_test.go"}})
	}
	h.front = h.open[0]
	return fixture{h, featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}, t}
}

func (f fixture) run(command, arguments string) *cmdexec.Execution {
	f.t.Helper()
	return f.Commands.Run(f.t, "navigation.files."+command, arguments)
}

func (f fixture) refuses(command, arguments, reason string) {
	f.t.Helper()
	before := f.c.State.Summary()
	f.Refuses(f.t, "navigation.files."+command, arguments, reason)
	if f.c.State.Summary() != before {
		f.t.Error(command, arguments, "changed the window")
	}
}

// loaded is a window that shows the files.
func loaded(t *testing.T) fixture {
	t.Helper()
	f := start(t)
	f.run("open", `{}`)
	f.run("load", `{}`)
	f.Finish(t)
	if !f.c.State.Loaded() {
		t.Fatal(f.Result)
	}
	return f
}

func (f fixture) window() navigationview.FilePicker {
	return f.c.Window(f.fakeHost, f.Text, Look{Short: func(id string) string { return id[:4] }})
}

// changes runs a command and gives what it has changed in the summary.
func (f fixture) changes(command, arguments string) (Summary, *cmdexec.Execution) {
	f.t.Helper()
	e := f.run(command, arguments)
	effects := featuretest.Effects(e)
	if len(effects) == 0 {
		f.t.Fatal(command, arguments, "changed nothing")
	}
	after := WindowFact.In(effects[0].After)
	if *after != f.c.State.Summary() {
		f.t.Errorf("%s: the receipt says %+v, the window is %+v", command, *after, f.c.State.Summary())
	}
	return *after, e
}

func TestOpening(t *testing.T) {
	f := start(t)
	got, e := f.changes("open", `{}`)
	if want := (Summary{Common: "/one.git", Worktree: "/one", Source: "one", RevisionDraft: "shown", Kind: "history", Open: true, Row: -1, Epoch: 1, ReadEpoch: 1}); got != want {
		t.Errorf("got %+v", got)
	}
	featuretest.ExpectKinds(t, e, "version-files.changed")
	if w := f.window(); f.uncovered != 1 || w.FocusQuery || !w.FocusRevision || w.FocusSerial != 1 || f.Waiting() != 0 {
		t.Errorf("%d %+v", f.uncovered, w)
	}

	// Again, it only comes to the front.
	if e := f.run("open", `{}`); len(featuretest.Effects(e)) != 0 || f.uncovered != 2 || f.c.State.Epoch() != 1 {
		t.Error("opening an open window changed it", f.c.State)
	}

	// After closing it shows what it had.
	f.run("load", `{}`)
	f.Finish(t)
	f.run("filter", `{"query":"main"}`)
	lifetime := f.c.State.Lifetime("run")
	f.run("close", `{}`)
	if f.c.State.Lifetime("run") == lifetime {
		t.Error("a field of the closed window lives on")
	}
	lifetime = f.c.State.Lifetime("run")
	got, _ = f.changes("open", `{}`)
	if !got.Loaded || got.Query != "main" || got.Matched != 2 || f.c.State.Lifetime("run") == lifetime || !f.window().FocusQuery || f.window().FocusRevision {
		t.Errorf("got %+v", got)
	}

	// Another version is asked for.
	got, _ = f.changes("open", `{"revision":"v1","repository":"one","worktree":"/one"}`)
	if got.Loaded || got.RevisionDraft != "v1" || got.Query != "main" || got.Selected != "" || got.Count != 0 || got.Revision != "" {
		t.Errorf("got %+v", got)
	}

	// For another repository nothing is left.
	f.run("configure", `{"kind":"blame"}`)
	f.front = f.open[1]
	got, _ = f.changes("open", `{}`)
	if got.Common != "/two.git" || got.RevisionDraft != "shown" || got.Query != "" || got.Kind != "history" {
		t.Errorf("got %+v", got)
	}
}

func TestOpeningRefuses(t *testing.T) {
	f := start(t)
	const elsewhere = "仓库来源或工作区已变化，请重新打开版本文件选择"
	f.refuses("open", `{"repository":"two"}`, elsewhere)
	f.refuses("open", `{"worktree":"/two"}`, elsewhere)
	f.refuses("open", `{"revision":"a\u0000"}`, "版本草稿格式无效")
	f.refuses("open", fmt.Sprintf(`{"revision":%q}`, strings.Repeat("a", 4097)), "版本草稿格式无效")
	f.refuses("open", `{"projectionToken":"old"}`, errChanged.Error())
	f.run("open", fmt.Sprintf(`{"revision":%q}`, strings.Repeat("a", 4096)))
}

func TestWhenCommandsCanRun(t *testing.T) {
	all := []string{"open", "configure", "load", "filter", "select", "activate", "cancel", "close"}
	const (
		unopened = "请先打开版本文件选择"
		moved    = "仓库来源或工作区已变化，请重新打开版本文件选择"
		unloaded = "请先加载版本文件候选"
		idle     = "当前没有版本文件查询"
	)
	for name, tc := range map[string]struct {
		change func(fixture)
		want   []string
	}{
		"nothing open":   {func(f fixture) { f.front = nil }, []string{"请先打开仓库", unopened, unopened, unopened, unopened, unopened, idle, ""}},
		"unavailable":    {func(f fixture) { f.front.missing = true }, []string{"仓库暂不可用，请重试", unopened, unopened, unopened, unopened, unopened, idle, ""}},
		"closed":         {func(fixture) {}, []string{"", unopened, unopened, unopened, unopened, unopened, idle, ""}},
		"open":           {func(f fixture) { f.run("open", `{}`) }, []string{"", "", "", "", unloaded, unloaded, idle, ""}},
		"reading":        {func(f fixture) { f.run("open", `{}`); f.run("load", `{}`) }, []string{"", "", "", "", unloaded, unloaded, "", ""}},
		"loaded":         {func(f fixture) { f.run("open", `{}`); f.run("load", `{}`); f.Finish(t) }, []string{"", "", "", "", "", "", idle, ""}},
		"other in front": {func(f fixture) { f.run("open", `{}`); f.front = f.open[1] }, []string{"", moved, moved, moved, moved, moved, idle, ""}},
		"other source":   {func(f fixture) { f.run("open", `{}`); f.front.source.Catalog = "new" }, []string{"", moved, moved, moved, moved, moved, idle, ""}},
		"other worktree": {func(f fixture) { f.run("open", `{}`); f.front.source.Worktree = "new" }, []string{"", moved, moved, moved, moved, moved, idle, ""}},
		"lost":           {func(f fixture) { f.run("open", `{}`); f.front.missing = true }, []string{"仓库暂不可用，请重试", moved, moved, moved, moved, moved, idle, ""}},
		"closing":        {func(f fixture) { f.Closes = true }, slices.Repeat([]string{"应用正在关闭"}, len(all))},
	} {
		f := start(t)
		tc.change(f)
		for i, command := range all {
			if got := f.c.Unavailable(f.fakeHost, "navigation.files."+command); got != tc.want[i] {
				t.Errorf("%s, %s: %q", name, command, got)
			}
		}
		if got := Feature().Rules[0].Unavailable(f.fakeHost, feature.Question{Command: loadCommand}); got != tc.want[2] {
			t.Errorf("%s: the rule says %q", name, got)
		}
	}
}

func TestDraftAndKind(t *testing.T) {
	f := loaded(t)
	f.refuses("configure", `{}`, "请提供版本或文件跳转方式")
	f.refuses("configure", `{"kind":"diff"}`, "文件跳转方式无效")
	f.refuses("configure", `{"kind":"diff","revision":"\u0000"}`, "版本草稿格式无效")
	was := f.c.State.Summary()
	got, _ := f.changes("configure", `{"kind":"blame"}`)
	want := was
	want.Kind = "blame"
	want.Epoch++
	if got != want {
		t.Errorf("got %+v", got)
	}
	if e := f.run("configure", `{"revision":"shown","kind":"blame"}`); len(featuretest.Effects(e)) != 0 {
		t.Error("the same choice is a change")
	}
	version := f.c.State.view.version
	f.c.State.view.position.Row = 2
	got, _ = f.changes("configure", `{"revision":""}`)
	if want := (Summary{Common: "/one.git", Worktree: "/one", Source: "one", Kind: "blame", Open: true, Row: -1, Epoch: want.Epoch + 1, ReadEpoch: was.ReadEpoch + 1}); got != want {
		t.Errorf("got %+v", got)
	}
	if f.c.State.view.position.Row != 0 || f.c.State.view.version == version {
		t.Error("the list of another version starts where the last one was")
	}
	f.refuses("load", `{}`, "请输入提交、分支或 tag")
}

func TestFilterAndSelect(t *testing.T) {
	f := loaded(t)
	if got := f.c.State.Summary(); got.Selected != "docs/readme.md" || got.Row != 0 || got.Count != 3 || got.Matched != 3 {
		t.Errorf("got %+v", got)
	}
	f.c.State.view.position.Row = 2
	got, _ := f.changes("filter", `{"query":"main"}`)
	if got.Matched != 2 || got.Selected != "src/main.go" || got.Row != 0 || f.c.State.view.position.Row != 0 || f.window().RevealIndex != 0 || f.window().RevealSerial != 2 {
		t.Errorf("got %+v %+v", got, f.c.State.view)
	}
	if want := []string{"src/main.go", "src/main_test.go"}; !slices.Equal(f.c.State.Paths(), want) {
		t.Error(f.c.State.Paths())
	}
	paths, rows := f.c.State.Paths(), f.window().Rows
	if len(rows) != 2 || len(rows[0].HeadMatches) == 0 || len(paths) != 2 {
		t.Fatal("missing highlighted files", rows)
	}
	first := rows[0].HeadMatches[0]
	paths[0], rows[0].Path, rows[0].HeadMatches[0] = "changed", "changed", -1
	if next := f.window().Rows; f.c.State.Paths()[0] != "src/main.go" || next[0].Path != "src/main.go" || next[0].HeadMatches[0] != first {
		t.Fatal("the visible list shares paths or highlights with the picker")
	}
	f.refuses("select", `{"path":"docs/readme.md"}`, "当前候选中没有此路径，请先调整查询")
	f.refuses("select", `{"path":"src/other.go"}`, "此版本没有该文件路径")
	f.refuses("select", `{"path":"../main.go"}`, "")
	got, _ = f.changes("select", `{"path":"src/main_test.go"}`)
	if got.Selected != "src/main_test.go" || got.Row != 1 {
		t.Errorf("got %+v", got)
	}
	// Without a query the matches are the same, and the selection too.
	if e := f.run("filter", `{}`); len(featuretest.Effects(e)) != 0 || f.c.State.Summary() != got {
		t.Errorf("got %+v", f.c.State.Summary())
	}
	got, _ = f.changes("filter", `{"query":"nothing"}`)
	if got.Matched != 0 || got.Selected != "" || got.Row != -1 || f.window().RevealSerial != 2 {
		t.Errorf("got %+v", got)
	}
}

func TestReading(t *testing.T) {
	f := start(t)
	f.run("open", `{"revision":"v1"}`)
	before := f.c.State.Summary()
	e := f.run("load", `{}`)
	target := e.Result.Target
	if WindowFact.In(*target) == nil || *WindowFact.In(*target) != before || target.Owner != f.front.Guard().Owner || feature.LifecycleFact.In(*target).Operation != "navigation.files.load" || feature.LifecycleFact.In(*target).Location != "/location" || feature.LifecycleFact.In(*target).Phase != "requested" {
		t.Errorf("target %+v", target)
	}
	if w := f.window(); !w.Loading || w.Status != "正在读取版本文件…" || !f.c.Report(f.fakeHost).Loading {
		t.Errorf("%+v", w)
	}
	// The search changes while the files are read.
	f.run("filter", `{"query":"test"}`)
	f.run("configure", `{"kind":"blame"}`)
	f.Finish(t)
	featuretest.ExpectKinds(t, e, "version-files.read.requested", "version-files.loaded")
	loaded := featuretest.Effects(e)[1]
	if got := f.c.State.Summary(); loaded.Before.Owner != f.front.Guard().Owner || *WindowFact.In(loaded.After) != got || !got.Loaded || got.Revision != f.front.commit || got.Count != 3 || got.Matched != 1 || got.Selected != "src/main_test.go" || got.Kind != "blame" || got.Snapshot == "" {
		t.Errorf("got %+v", got)
	}
	if !slices.Equal(f.front.read, []string{"v1"}) || !f.window().FocusQuery {
		t.Error(f.front.read, f.c.State.view)
	}

	// Reading again drops the files, not the selection.
	f.run("load", `{}`)
	if got := f.c.State.Summary(); got.Loaded || got.Count != 0 || got.Revision != "" || got.Selected != "src/main_test.go" {
		t.Errorf("got %+v", got)
	}
	f.front.err = errors.New("no such version")
	f.Finish(t)
	if got := f.c.State.Summary(); got.Loaded || f.c.Report(f.fakeHost).Error != "no such version" {
		t.Errorf("got %+v", got)
	}
	f.front.err = nil
	f.front.files = []string{"a", "a"}
	f.run("load", `{}`)
	f.Finish(t)
	f.Failed(t, "task_failed", false)

	f.windowed = false
	f.refuses("load", `{}`, "此命令需要应用窗口")
	f.windowed = true
	f.front.refused = errors.New("no program")
	f.refuses("load", `{}`, "no program")
}

func TestReadingEndsWithItsTarget(t *testing.T) {
	for name, change := range map[string]func(fixture){
		"canceled":       func(f fixture) { f.run("cancel", `{}`) },
		"closed":         func(f fixture) { f.run("close", `{}`) },
		"other version":  func(f fixture) { f.run("configure", `{"revision":"v2"}`) },
		"read again":     func(f fixture) { f.run("load", `{}`) },
		"other page":     func(f fixture) { f.front.page++ },
		"other source":   func(f fixture) { f.front.source.Catalog = "new" },
		"other in front": func(f fixture) { f.front = f.open[1] },
		"unavailable":    func(f fixture) { f.front.missing = true },
		"closing":        func(f fixture) { f.Closes = true },
	} {
		f := start(t)
		f.run("open", `{}`)
		e := f.run("load", `{}`)
		install := f.Next(t)
		change(f)
		install()
		if len(featuretest.Effects(e)) != 1 || f.c.State.Loaded() {
			t.Error(name, "showed the files")
		}
	}
}

func TestStoppingAReading(t *testing.T) {
	for command, open := range map[string]bool{"cancel": true, "close": false} {
		f := start(t)
		f.run("open", `{}`)
		load := f.run("load", `{}`)
		before := f.c.State.Summary()
		got, e := f.changes(command, `{}`)
		featuretest.ExpectKinds(t, e, "version-files.changed", "task.cancel.requested")
		want := before
		want.Open, want.Epoch, want.ReadEpoch = open, before.Epoch+1, before.ReadEpoch+1
		stopped := featuretest.Effects(e)[1]
		wantTask := feature.TaskSummary{Name: "version-files", Generation: 1, ExecutionID: load.Result.RequestID}
		if got != want || f.front.slot.Busy || *feature.TaskFact.In(stopped.Before) != wantTask {
			t.Errorf("%s: %+v %+v", command, got, feature.TaskFact.In(stopped.Before))
		}
		wantTask.Requested = true
		if *feature.TaskFact.In(stopped.After) != wantTask {
			t.Errorf("%s: %+v", command, feature.TaskFact.In(stopped.After))
		}
	}
	f := start(t)
	f.refuses("cancel", `{}`, "当前没有版本文件查询")
	if e := f.run("close", `{}`); len(featuretest.Effects(e)) != 0 || f.uncovered != 0 {
		t.Error("closing a closed window changed it")
	}
}

func TestACommandHoldsForWhatItsCallerHasSeen(t *testing.T) {
	for name, change := range map[string]func(fixture){
		"filter":  func(f fixture) { f.run("filter", `{"query":"main"}`) },
		"reading": func(f fixture) { f.run("load", `{}`) },
		"page":    func(f fixture) { f.front.page++ },
		"program": func(f fixture) { f.front.access = "other git" },
		"reopened": func(f fixture) {
			f.run("close", `{}`)
			f.run("open", `{}`)
		},
	} {
		f := loaded(t)
		token := f.c.Token(f.fakeHost)
		arguments := fmt.Sprintf(`{"kind":"blame","projectionToken":%q}`, token)
		v, err := f.Prepare(configureCommand, arguments)
		if err != nil {
			t.Fatal(err)
		}
		read, err := f.Prepare(loadCommand, `{}`)
		if err != nil {
			t.Fatal(err)
		}
		e, load := f.Start(t, configureCommand, v), f.Start(t, loadCommand, read)
		change(f)
		f.refuses("configure", arguments, errChanged.Error())
		f.refuses("load", fmt.Sprintf(`{"projectionToken":%q}`, token), errChanged.Error())
		before, waiting := f.c.State.Summary(), f.Waiting()
		if v.Apply(f.fakeHost, e) != errChanged || read.Apply(f.fakeHost, load) != errChanged || f.c.State.Summary() != before || f.Waiting() != waiting {
			t.Error(name, "a late command ran")
		}
	}
	// Where the list is belongs to nobody's decision.
	f := loaded(t)
	token := f.c.Token(f.fakeHost)
	f.c.State.view.position.Row = 1
	if f.c.Token(f.fakeHost) != token {
		t.Error("scrolling makes a command late")
	}
}

func TestTheIntentsKeepNothing(t *testing.T) {
	f := loaded(t)
	for id, arguments := range map[string]string{filterCommand: `{"query":"main"}`, loadCommand: `{}`} {
		v, err := f.Prepare(id, arguments)
		if err != nil {
			t.Fatal(err)
		}
		s, err := v.Start(f.fakeHost)
		if err != nil {
			t.Fatal(err)
		}
		s.Release()
		switch v := v.(type) {
		case *change:
			if v.next.candidates != nil || v.stops != nil {
				t.Error("a change keeps the files")
			}
		case *loading:
			if v.next.source != (Source{}) || v.repository != nil || v.reader.Files != nil {
				t.Error("a reading keeps its repository")
			}
		}
	}
}

func TestFollowing(t *testing.T) {
	f := loaded(t)
	f.run("filter", `{"query":"main"}`)
	follow := func() *cmdexec.Execution {
		e := f.Begin(t, "repo.close", feature.Start{}, nil)
		if err := f.c.Follow(f.fakeHost, e); err != nil {
			t.Error(err)
		}
		return e
	}
	if e := follow(); len(featuretest.Effects(e)) != 0 || !f.c.State.Open() {
		t.Error("nothing had changed")
	}
	f.run("load", `{}`)
	before, lifetime := f.c.State.Summary(), f.c.State.Lifetime("run")
	f.front = f.open[1]
	e := follow()
	featuretest.ExpectKinds(t, e, "version-files.context.invalidated", "task.cancel.requested")
	want := before
	want.Open, want.Epoch, want.ReadEpoch = false, before.Epoch+1, before.ReadEpoch+1
	if effect := featuretest.Effects(e)[0]; *WindowFact.In(effect.Before) != before || *WindowFact.In(effect.After) != want || f.c.State.Summary() != want || f.c.State.Lifetime("run") == lifetime || f.open[0].slot.Busy {
		t.Errorf("got %+v", f.c.State.Summary())
	}
	if e := follow(); len(featuretest.Effects(e)) != 0 {
		t.Error("a closed window has nothing to lose")
	}

	// The files go with the repository.
	f = loaded(t)
	f.run("close", `{}`)
	f.front, f.open = f.open[1], f.open[1:]
	e = f.Begin(t, "repo.close", feature.Start{}, nil)
	if err := f.c.Follow(f.fakeHost, e); err != nil {
		t.Error(err)
	}
	featuretest.ExpectKinds(t, e, "version-files.context.invalidated")
	if got := f.c.State.Summary(); got.Count != 0 || got.Loaded || got.Snapshot != "" || got.Row != -1 || got.RevisionDraft != "shown" || got.Revision == "" || got.Selected == "" || f.c.State.owner != 0 || f.window().FocusQuery {
		t.Errorf("got %+v", got)
	}
	e = f.Begin(t, "repo.close", feature.Start{}, nil)
	if err := f.c.Follow(f.fakeHost, e); err != nil {
		t.Error(err)
	}
	if len(featuretest.Effects(e)) != 0 {
		t.Error("the repository was lost twice")
	}
}

func TestSaving(t *testing.T) {
	f := loaded(t)
	f.run("filter", `{"query":"main"}`)
	f.run("select", `{"path":"src/main_test.go"}`)
	f.run("configure", `{"kind":"blame"}`)
	f.reading = &navigationview.Reading{Position: stdwidgets.ListPosition{Row: 1, Offset: 3}, Version: f.c.State.view.version}
	v := f.c.Save(f.fakeHost)
	want := Saved{Present: true, Open: true, Position: stdwidgets.ListPosition{Row: 1, Offset: 3}, Common: "/one.git", Worktree: "/one", Source: "one", RevisionDraft: "shown", Query: "main", Kind: "blame", Selected: "src/main_test.go", Revision: f.front.commit}
	if v != want {
		t.Errorf("got %+v", v)
	}
	f.reading = nil

	was := f.c.State
	f.run("load", `{}`)
	f.c.Restore(f.fakeHost, Saved{})
	if !f.front.slot.Busy {
		t.Error("nothing was saved, and that was restored")
	}
	f.c.Restore(f.fakeHost, v)
	got := f.c.State
	if got.Save() != want || got.Loaded() || !got.Summary().Restoring || got.owner != 1 || got.row != -1 || f.front.slot.Busy || got.epoch <= was.epoch || got.readEpoch <= was.readEpoch || got.session <= was.session || got.view.version <= was.view.version || f.window().FocusQuery || f.window().FocusRevision || f.window().RevealSerial != 0 {
		t.Errorf("got %+v", got)
	}

	// The list was empty when this was reported; the saved place stays.
	f.c.Install(navigationui.Report{Reading: navigationview.Reading{Version: got.view.version}})
	f.run("load", `{}`)
	f.Finish(t)
	if s := f.c.State; s.view.position != want.Position || s.view.version <= got.view.version || s.Summary().Restoring || s.selected != "src/main_test.go" || s.view.revealSerial != 0 {
		t.Errorf("got %+v", s)
	}

	for name, change := range map[string]func(){
		"commit":    func() { f.front.commit = strings.Repeat("b", 40) },
		"selection": func() { f.front.files = []string{"src/main.go"} },
	} {
		commit, files := f.front.commit, f.front.files
		change()
		f.c.Restore(f.fakeHost, v)
		f.run("load", `{}`)
		f.Finish(t)
		if s := f.c.State; s.view.position.Row != 0 || s.view.revealSerial != 1 {
			t.Errorf("another %s: %+v", name, s.view)
		}
		f.front.commit, f.front.files = commit, files
	}

	empty := v
	empty.Query = "absent"
	f.c.Restore(f.fakeHost, empty)
	f.run("load", `{}`)
	f.Finish(t)
	if s := f.c.State.Summary(); !s.Loaded || s.Matched != 0 || s.Row != -1 || s.Selected != "" {
		t.Fatal("empty filtered snapshot retained a hidden target", s)
	}

	// Searching again starts a new list.
	f.c.Restore(f.fakeHost, v)
	f.run("filter", `{"query":"docs"}`)
	if s := f.c.State; s.Summary().Restoring || s.view.position.Row != 0 {
		t.Errorf("got %+v", s)
	}

	f.front = f.open[1]
	v.Kind = "other"
	f.c.Restore(f.fakeHost, v)
	if s := f.c.State; s.Open() || s.kind != "history" || s.owner != 0 || s.query != "main" {
		t.Errorf("got %+v", s)
	}
	if s := Restore(want); s.Save() != want || s.Loaded() {
		t.Errorf("got %+v", s)
	}
}

func TestChoosingAFile(t *testing.T) {
	f := loaded(t)
	text := func(s string) *string { return &s }
	choose := func(args OpenRequest) *Choice {
		t.Helper()
		owner, v, err := f.c.resolveChoice(f.fakeHost, args)
		if owner != f.front {
			t.Fatal("different repository admitted", owner)
		}
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	v := choose(OpenRequest{})
	if want := (Choice{Source: f.front.source, Revision: f.front.commit, Path: "docs/readme.md", Window: f.c.State.Summary()}); *v != want {
		t.Errorf("got %+v", v)
	}
	// A file that the query hides can be named.
	f.run("filter", `{"query":"main"}`)
	if f.c.Holds(f.fakeHost, v) {
		t.Error("holds after another search")
	}
	v = choose(OpenRequest{Path: text("docs/readme.md"), Kind: "blame", Token: f.c.Token(f.fakeHost)})
	if !v.Blame || v.Path != "docs/readme.md" || !f.c.Holds(f.fakeHost, v) {
		t.Errorf("got %+v", v)
	}
	for want, args := range map[string]OpenRequest{errChanged.Error(): {Token: "old"}, "文件跳转方式无效": {Kind: "diff"}, "此版本没有该文件路径": {Path: text("gone")}} {
		if _, _, err := f.c.resolveChoice(f.fakeHost, args); err == nil || err.Error() != want {
			t.Error(want, err)
		}
	}

	owner := cmdkernel.Owner{PageID: "page"}
	before := f.c.State.Summary()
	effect, leave := f.c.Leave(f.fakeHost, v, owner, true)
	after := before
	after.Open, after.Kind = false, "blame"
	after.Epoch++
	after.ReadEpoch++
	if effect.Kind != "version-files.activated" || *WindowFact.In(effect.Before) != before || *WindowFact.In(effect.After) != after || effect.After.Path != v.Path || effect.After.Revision != v.Revision || effect.Before.Path != v.Path || effect.Before.Revision != v.Revision || effect.Before.Owner != owner || effect.After.Owner != owner || f.c.State.Summary() != before {
		t.Errorf("got %+v", effect)
	}
	f.reading = &navigationview.Reading{Position: stdwidgets.ListPosition{Row: 1}, Version: f.c.State.view.version}
	leave()
	if f.c.State.Summary() != after || f.c.State.view.position.Row != 1 || f.window().FocusQuery || f.c.Holds(f.fakeHost, v) {
		t.Errorf("got %+v", f.c.State)
	}
	if _, _, err := f.c.resolveChoice(f.fakeHost, OpenRequest{}); err == nil {
		t.Error("chose from a closed window")
	}
	_, leave = f.c.Leave(f.fakeHost, v, owner, false)
	if leave(); f.c.State.kind != "history" {
		t.Error(f.c.State.kind)
	}
}

func TestReport(t *testing.T) {
	f := start(t)
	if v := f.c.Report(f.fakeHost); v.Candidates == nil || v.Limit != 50000 || v.MaxBytes != 8<<20 {
		t.Errorf("got %+v", v)
	}
	f = loaded(t)
	f.run("filter", `{"query":"main"}`)
	v := f.c.Report(f.fakeHost)
	s := f.c.State.Summary()
	files := []File{{f.c.State.matches[0].item.id, "src/main.go"}, {f.c.State.matches[1].item.id, "src/main_test.go"}}
	want := Report{Token: f.c.Token(f.fakeHost), Open: true, Repository: "/one.git", Worktree: "/one", Source: "one", RevisionDraft: "shown", Revision: s.Revision, Query: "main", Kind: "history", Selected: "src/main.go", Loaded: true, Snapshot: s.Snapshot, Count: 3, Matched: 2, Limit: 50000, MaxBytes: 8 << 20, Candidates: files}
	if !reflect.DeepEqual(v, want) {
		t.Errorf("got %+v", v)
	}
	if got := f.c.State.FormValues(); !reflect.DeepEqual(got, map[string]string{"revision": "shown", "query": "main", "kind": "history", "path": "src/main.go"}) {
		t.Error(got)
	}
	data, err := json.Marshal(f.c.State.Summary())
	if err != nil || !bytes.Contains(data, []byte(`"sourceId":"one"`)) {
		t.Error(string(data), err)
	}
}

func TestWindow(t *testing.T) {
	f := start(t)
	f.run("open", `{"revision":"v1"}`)
	if w := f.window(); w.Status != "在版本框按回车，或点击“加载文件”" || len(w.Rows) != 0 || !w.Open || w.RevisionDraft != "v1" || w.Selected != -1 || w.Token != f.c.Token(f.fakeHost) || w.Scene != f.c.Scene(f.fakeHost) {
		t.Errorf("got %+v", w)
	}
	f.front.slot.Err = "fatal: Needed a single revision"
	if w := f.window(); w.Error != "找不到版本「v1」，请检查分支、标签或提交号" || w.ResolvedRevision != "fatal: Needed a single revision" {
		t.Errorf("got %+v", w)
	}
	f.front.files = []string{"long/path/of/one/file/that/is/cut.go", "a/cut.go"}
	f.run("load", `{}`)
	f.Finish(t)
	f.run("filter", `{"query":"lcut"}`)
	w := f.window()
	if w.Status != "匹配 1 项，共 2 个文件 · name · aaaa" || len(w.Rows) != 1 {
		t.Fatalf("got %+v", w)
	}
	row := w.Rows[0]
	if row.Head+row.Tail != row.Path || row.Tail == "" || len(row.HeadMatches) == 0 || len(row.TailMatches) == 0 || row.Key == "" {
		t.Errorf("got %+v", row)
	}
	for _, i := range row.TailMatches {
		if i < 0 || i >= len(row.Tail) {
			t.Error("a match outside the end", row)
		}
	}
	// What a row opens changes with the version, not with the selection.
	key, scene := w.TargetKey, w.Scene
	f.run("filter", `{"query":""}`)
	if f.window().TargetKey == key || f.window().Rows[0].Hint == "" {
		t.Error(f.window())
	}
	key = f.window().TargetKey
	f.run("select", `{"path":"long/path/of/one/file/that/is/cut.go"}`)
	if f.window().TargetKey != key {
		t.Error("selecting a row changes them all")
	}
	f.front.access = "other git"
	if f.window().TargetKey == key {
		t.Error("a row outlives the program that it was read with")
	}
	f.selection = "1:2"
	if f.c.Scene(f.fakeHost) == scene {
		t.Error("the window outlives its page")
	}
	f.run("close", `{}`)
	if f.c.Scene(f.fakeHost) != "" {
		t.Error("a closed window is drawn")
	}
}

func TestReportsOfTheWindow(t *testing.T) {
	f := loaded(t)
	w := f.window()
	report := navigationui.Report{Scene: w.Scene, Reading: navigationview.Reading{Position: stdwidgets.ListPosition{Row: 2, Offset: 1}, Version: w.Reading.Version}}
	if err := f.c.Check(f.fakeHost, w, report); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*navigationui.Report){
		"scene":   func(r *navigationui.Report) { r.Scene = "other" },
		"version": func(r *navigationui.Report) { r.Reading.Version++ },
		"row":     func(r *navigationui.Report) { r.Reading.Position.Row = -1 },
		"input":   func(r *navigationui.Report) { r.Inputs = []navigationui.Input{{Key: "other"}} },
	} {
		bad := report
		change(&bad)
		if f.c.Check(f.fakeHost, w, bad) == nil {
			t.Error("accepted another", name)
		}
	}
	report.Inputs = []navigationui.Input{{Key: "version-files/revision"}, {Key: "version-files/query"}}
	if err := f.c.Check(f.fakeHost, w, report); err != nil {
		t.Error(err)
	}
	serial := w.FocusSerial
	f.c.Install(navigationui.Report{Reading: report.Reading, FocusConsumed: serial - 1})
	if !f.window().FocusQuery || f.window().Reading != report.Reading {
		t.Errorf("got %+v", f.c.State.view)
	}
	f.c.Install(navigationui.Report{Reading: navigationview.Reading{Version: 99}, FocusConsumed: serial})
	if f.window().FocusQuery || f.window().Reading != report.Reading {
		t.Errorf("got %+v", f.c.State.view)
	}
	f.c.State = f.c.State.WithQueryFocus()
	if !f.c.State.SeeksQuery() || f.window().FocusSerial != serial+1 {
		t.Errorf("got %+v", f.c.State.view)
	}
	f.run("filter", `{"query":"main"}`)
	if f.c.Check(f.fakeHost, w, report) == nil {
		t.Error("accepted a report about an older window")
	}
}

func TestOrders(t *testing.T) {
	f := loaded(t)
	w := f.window()
	act := func(kind navigationview.ActionKind, name, value, target, direction string) navigationui.Action {
		return navigationui.Action{Scene: w.Scene, Token: w.Token, Kind: kind, Name: name, Value: value, Target: target, Direction: direction}
	}
	token, _ := json.Marshal(w.Token)
	for _, tc := range []struct {
		action    navigationui.Action
		command   string
		arguments string
		continues bool
	}{
		{act(navigationview.Input, "revision", "", "", ""), configureCommand, `"revision":""`, true},
		{act(navigationview.Input, "query", "a", "", ""), filterCommand, `"query":"a"`, true},
		{act(navigationview.Category, "", "blame", "", ""), configureCommand, `"kind":"blame"`, true},
		{act(navigationview.Load, "", "", "", ""), loadCommand, ``, false},
		{act(navigationview.Cancel, "", "", "", ""), cancelCommand, ``, false},
		{act(navigationview.Close, "", "", "", ""), closeCommand, ``, false},
		{act(navigationview.Commands, "", "", "", ""), "commands.open", ``, false},
		{act(navigationview.Select, "", "", "src/main.go", ""), selectCommand, `"path":"src/main.go"`, true},
		{act(navigationview.Select, "", "", "", "next"), selectCommand, `"path":"src/main.go"`, true},
		{act(navigationview.Select, "", "", "", "previous"), selectCommand, `"path":"src/main_test.go"`, true},
		{act(navigationview.Activate, "", "", "src/main.go", ""), ActivateCommand, `"path":"src/main.go"`, false},
		{act(navigationview.Activate, "", "", "", ""), ActivateCommand, `"path":"docs/readme.md"`, false},
	} {
		got, err := f.c.Order(f.fakeHost, w, w.Token, tc.action)
		arguments, _ := json.Marshal(got.Arguments)
		want := `{"projectionToken":` + string(token) + `}`
		if tc.command == "commands.open" {
			want = "{}"
		} else if tc.arguments != "" {
			want = `{` + tc.arguments + `,` + want[1:]
		}
		if err != nil || got.Command != tc.command || got.Continues != tc.continues || string(arguments) != want {
			t.Errorf("%+v: %+v %s %v", tc.action, got, arguments, err)
		}
	}
	for _, action := range []navigationui.Action{act(99, "", "", "", ""), act(navigationview.Input, "other", "", "", ""), act(navigationview.Select, "", "", "gone", ""), act(navigationview.Select, "", "", "", "up"), {Kind: navigationview.Load, Scene: w.Scene, Token: "old"}, {Kind: navigationview.Load, Scene: "old", Token: w.Token}} {
		if got, err := f.c.Order(f.fakeHost, w, w.Token, action); err == nil {
			t.Errorf("%+v: %+v", action, got)
		}
	}

	// Enter right after typing opens what was found.
	f.run("filter", `{"query":"main"}`)
	if _, err := f.c.Order(f.fakeHost, w, w.Token, act(navigationview.Load, "", "", "", "")); err == nil {
		t.Error("an order for the window before")
	}
	got, err := f.c.Order(f.fakeHost, w, f.c.Token(f.fakeHost), act(navigationview.Activate, "", "", "", ""))
	if err != nil || *got.Arguments.Path != "src/main.go" {
		t.Error(got, err)
	}
	f.run("filter", `{"query":"nothing"}`)
	w = f.window()
	for _, action := range []navigationui.Action{act(navigationview.Activate, "", "", "", ""), act(navigationview.Select, "", "", "", "next"), act(navigationview.Select, "", "", "", "")} {
		if got, err := f.c.Order(f.fakeHost, w, w.Token, action); err != nil || got.Command != "" {
			t.Errorf("%+v: %+v %v", action, got, err)
		}
	}
	f.Closes = true
	if _, err := f.c.Order(f.fakeHost, w, w.Token, act(navigationview.Close, "", "", "", "")); err == nil {
		t.Error("an order while the application closes")
	}
}

func TestListingIsLimitedAndCanBeCanceled(t *testing.T) {
	files := make([]gitread.File, pathLimit+1)
	for i := range files {
		files[i].Path = fmt.Sprintf("path/%06d.txt", i)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if v, err := list(ctx, files, Source{}, "revision"); err != context.Canceled || v.candidates != nil {
		t.Error(len(v.candidates), err)
	}
	if v, err := list(t.Context(), files[1:], Source{}, "revision"); err != nil || len(v.candidates) != pathLimit {
		t.Error(len(v.candidates), err)
	}
}

func TestWhereTheListIs(t *testing.T) {
	at := func(f fixture, row int) {
		f.reading = &navigationview.Reading{Position: stdwidgets.ListPosition{Row: row}, Version: f.c.State.view.version}
	}
	f := loaded(t)
	at(f, 2)
	f.run("configure", `{"kind":"blame"}`)
	if f.c.State.view.position.Row != 2 {
		t.Error("another way to open a file moved the list")
	}
	at(f, 1)
	f.front = f.open[1]
	if err := f.c.Follow(f.fakeHost, f.Begin(t, "repo.close", feature.Start{}, nil)); err != nil || f.c.State.view.position.Row != 1 {
		t.Error("the list moved when its repository left", err)
	}

	// Scrolling between a command and its turn is not undone by it.
	f = loaded(t)
	v, err := f.Prepare(configureCommand, `{"kind":"blame"}`)
	if err != nil {
		t.Fatal(err)
	}
	e := f.Start(t, configureCommand, v)
	f.c.State.view.position.Row = 1
	if err := v.Apply(f.fakeHost, e); err != nil || f.c.State.view.position.Row != 1 || f.c.State.kind != "blame" {
		t.Errorf("%v %+v", err, f.c.State)
	}

	version := f.c.State.view.version
	f.run("select", `{"path":"src/main_test.go"}`)
	if f.c.State.view.position.Row != 0 || f.c.State.view.version == version {
		t.Error("a selection keeps the place")
	}
	f.run("load", `{}`)
	f.Finish(t)
	if w := f.window(); w.Selected != 2 || w.RevealIndex != 2 {
		t.Errorf("got %+v", w)
	}

	// Nothing that was found before is there.
	f.run("filter", `{"query":"main"}`)
	f.front.files = []string{"docs/readme.md"}
	f.run("load", `{}`)
	f.Finish(t)
	if got := f.c.State.Summary(); got.Selected != "" || got.Row != -1 || got.Matched != 0 || got.Count != 1 {
		t.Errorf("got %+v", got)
	}
}

func TestAReadingStopsWithWhatItIsFor(t *testing.T) {
	for name, change := range map[string]func(fixture) *cmdexec.Execution{
		"version": func(f fixture) *cmdexec.Execution { return f.run("configure", `{"revision":"v2"}`) },
		"repository": func(f fixture) *cmdexec.Execution {
			f.c.State.view.position.Row = 2
			f.front = f.open[1]
			return f.run("open", `{}`)
		},
	} {
		f := start(t)
		f.run("open", `{}`)
		before := f.c.State.Summary()
		f.run("load", `{}`)
		if got := f.c.State.Summary(); got.Epoch != before.Epoch+1 || got.ReadEpoch != before.ReadEpoch+1 {
			t.Errorf("%s: got %+v", name, got)
		}
		version := f.c.State.view.version
		before = f.c.State.Summary()
		featuretest.ExpectKinds(t, change(f), "version-files.changed", "task.cancel.requested")
		got := f.c.State.Summary()
		if f.open[0].slot.Busy || got.ReadEpoch != before.ReadEpoch+1 || got.Epoch != before.Epoch+1 || f.c.State.view.position.Row != 0 || f.c.State.view.version == version {
			t.Errorf("%s: %+v %+v", name, got, f.c.State.view)
		}
	}
	f := loaded(t)
	before := f.c.State.Summary()
	f.run("load", `{}`)
	f.Finish(t)
	if got := f.c.State.Summary(); got.Epoch != before.Epoch+2 || got.ReadEpoch != before.ReadEpoch+1 {
		t.Errorf("got %+v", got)
	}
}

func TestTheGuardOfAReading(t *testing.T) {
	prepared := func() (fixture, *loading) {
		f := start(t)
		f.run("open", `{}`)
		v, ok := cmdexec.IntentAs[*loading](f.run("load", `{}`))
		if !ok {
			t.Fatal("no reading")
		}
		return f, v
	}
	f, v := prepared()
	want := f.front.Guard()
	want.Requests = []cmdkernel.RequestFence{{Lane: "version-files-load", Generation: 1}, {Lane: "version-files-data", Generation: f.c.State.readEpoch}}
	if got := v.TaskGuard(1); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v", got)
	}
	if !reflect.DeepEqual(v.TaskGuard(2), feature.Gone()) {
		t.Error("another reading has its guard")
	}
	for name, change := range map[string]func(fixture){
		"closing": func(f fixture) { f.Closes = true },
		"slot":    func(f fixture) { f.front.slot.Seq++ },
		"closed":  func(f fixture) { f.c.State.open = false },
		"read":    func(f fixture) { f.c.State.readEpoch++ },
		"draft":   func(f fixture) { f.c.State.draft = "v2" },
		"page":    func(f fixture) { f.front.page++ },
	} {
		f, v := prepared()
		if change(f); !reflect.DeepEqual(v.TaskGuard(1), feature.Gone()) {
			t.Error("the files arrive after another", name)
		}
	}
}

func TestAChangeEndsWithItsCommand(t *testing.T) {
	for name, stop := range map[string]func(fixture, *cmdexec.Execution){
		"closing":  func(f fixture, _ *cmdexec.Execution) { f.Closes = true },
		"canceled": func(_ fixture, e *cmdexec.Execution) { e.Kernel.Cancel("canceled", "") },
	} {
		f := loaded(t)
		v, err := f.Prepare(filterCommand, `{"query":"main"}`)
		if err != nil {
			t.Fatal(err)
		}
		e := f.Start(t, filterCommand, v)
		before := f.c.State.Summary()
		if stop(f, e); v.Apply(f.fakeHost, e) != errChanged || f.c.State.Summary() != before {
			t.Error(name, "a change after the end")
		}
	}
}

func TestWhatFollowingReports(t *testing.T) {
	for name, tc := range map[string]struct {
		change func(fixture)
		count  int
	}{
		"behind": {func(f fixture) { f.front = f.open[1] }, 3},
		"gone":   {func(f fixture) { f.front, f.open = f.open[1], f.open[1:] }, 0},
	} {
		f := loaded(t)
		f.c.State.view.focusRevision = true
		tc.change(f)
		e := f.Begin(t, "repo.close", feature.Start{}, nil)
		if err := f.c.Follow(f.fakeHost, e); err != nil {
			t.Fatal(err)
		}
		got := *WindowFact.In(featuretest.Effects(e)[0].After)
		if w := f.window(); got != f.c.State.Summary() || got.Count != tc.count || w.FocusQuery || w.FocusRevision {
			t.Errorf("%s: %+v %+v", name, got, w)
		}
	}
	f := loaded(t)
	f.c.State.view.focusRevision = true
	if s := f.c.State.left("blame"); s.view.focusRevision {
		t.Error("a window that was left seeks the focus")
	}
	if s := f.c.State.focused(f.c.State.view.focusSerial); s.view.focusRevision {
		t.Error("the focus is asked for twice")
	}
}

func TestDefinitions(t *testing.T) {
	front := []string{openCommand, configureCommand, filterCommand, selectCommand}
	for _, c := range Feature().Commands {
		d := c.Definition()
		if d.FrontOnly != slices.Contains(front, d.ID) || d.ApplicationControl != (d.ID == loadCommand) || d.Async != (d.ID == loadCommand || d.ID == ActivateCommand) || d.Candidate != (d.ID == ActivateCommand) {
			t.Errorf("%s: %+v", d.ID, d)
		}
		if i := slices.IndexFunc(d.Parameters, func(p feature.Parameter) bool { return p.Required }); (i >= 0) != (d.ID == selectCommand) {
			t.Errorf("%s: %+v", d.ID, d.Parameters)
		}
	}
}

func TestActivatingARowAfterTyping(t *testing.T) {
	f := loaded(t)
	w := f.window()
	f.run("filter", `{"query":"main"}`)
	got, err := f.c.Order(f.fakeHost, w, f.c.Token(f.fakeHost), navigationui.Action{Scene: w.Scene, Token: w.Token, Kind: navigationview.Activate, Target: "src/main_test.go"})
	if err != nil || *got.Arguments.Path != "src/main_test.go" {
		t.Error("another file than the one that was pointed at", got, err)
	}
}

func TestTheBytesOfAListingAreLimited(t *testing.T) {
	files := make([]gitread.File, pathBytes/64)
	for i := range files {
		files[i].Path = fmt.Sprintf("%064d", i)
	}
	if len(files) > pathLimit {
		files = nil
		for i := range pathBytes / 256 {
			files = append(files, gitread.File{Path: fmt.Sprintf("%0256d", i)})
		}
	}
	if v, err := list(t.Context(), files, Source{}, "revision"); err != nil || len(v.candidates) != len(files) {
		t.Error(len(v.candidates), err)
	}
	if v, err := list(t.Context(), append(files, gitread.File{Path: "a"}), Source{}, "revision"); err == nil || v.candidates != nil {
		t.Error("one byte too many", len(v.candidates), err)
	}
}

func TestMatchesAreSplitWithThePath(t *testing.T) {
	f := start(t)
	f.front.files = []string{"long/path/of/one/file/that/is/cut.go"}
	f.run("open", `{}`)
	f.run("load", `{}`)
	f.Finish(t)
	f.run("filter", `{"query":"that"}`)
	row := f.window().Rows[0]
	if row.Tail != "that/is/cut.go" || len(row.HeadMatches) != 0 || !slices.Equal(row.TailMatches, []int{0, 1, 2, 3}) {
		t.Errorf("got %+v", row)
	}
}

func (r *fakeRepository) OpenFile(_ OpenRequest, choice *Choice) (feature.Intent[Host], error) {
	r.choice = choice
	return nil, errors.New("page reader")
}

func TestActivationBindsOnlyValidatedFilesToTheCurrentOwner(t *testing.T) {
	f := loaded(t)
	for _, command := range Feature().Commands {
		if command.Definition().ID != ActivateCommand {
			continue
		}
		if _, err := command.Prepare(f.fakeHost, []byte(`{"path":"docs/readme.md","kind":"blame","projectionToken":"stale"}`)); err == nil || err.Error() != errChanged.Error() || f.front.choice != nil {
			t.Fatal("stale activation reached the reader", err)
		}
		if _, err := command.Prepare(f.fakeHost, []byte(`{"path":"docs/readme.md","kind":"blame"}`)); err == nil || err.Error() != "page reader" {
			t.Fatal("missing page preparation", err)
		}
		if choice := f.front.choice; choice == nil || !choice.Blame || choice.Path != "docs/readme.md" || choice.Revision != f.front.commit || !f.c.Holds(f.fakeHost, choice) {
			t.Fatal("wrong page choice", choice)
		}
		return
	}
	t.Fatal("missing version activation command")
}
