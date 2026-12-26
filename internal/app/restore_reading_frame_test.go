package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/gitread"
	"xggit/internal/stdreader"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestRestoredCodeReadingSurvivesFirstDetailFrames(t *testing.T) {
	a, s, p := operationFixture(t)
	a.colors = colors.New("gitweb", nil)
	var body strings.Builder
	for i := range 240 {
		fmt.Fprintf(&body, "fixture line %03d version 8\n", i)
	}
	p.commit = gitread.Commit{OID: "selected-version", Message: "Restored selection"}
	p.Comparison = gitread.Comparison{Old: "parent", New: p.commit.OID}
	p.files = p.files.WithFiles([]gitread.File{{Path: "fixture.txt", Status: "M"}}, p.mode == 1)
	p.files = p.files.Arranged(p.mode == 1, true)
	setFileIdentity(p, p.files.Files()[0])
	p.sourceRev = p.commit.OID
	setBodySourceFixture(p, textCode(p.currentPath, []byte(body.String())))
	p.preview = 1
	reading := p.fileBodyReadingValue().Code
	reading.Y, reading.AnchorLine = 897, 46
	reading.Selections = []editor.Selection{{Anchor: 1619, Head: 1619}}
	restoreBodySourceFixture(p, reading)
	encoded, err := json.Marshal(capturePage(p))
	if err != nil {
		t.Fatal(err)
	}
	var saved savedPage
	if err := json.Unmarshal(encoded, &saved); err != nil {
		t.Fatal(err)
	}
	q := newPage(p.repo, "history", "history")
	applyPageInputs(q, saved)
	q.commit = p.commit
	q.files = p.files
	q.files = q.files.Arranged(q.mode == 1, true)
	setFileIdentity(q, q.files.Files()[0])
	q.sourceRev = q.commit.OID
	setBodySourceFixture(q, textCode(q.currentPath, []byte(body.String())))
	restoreReadingPreview(q)
	s.pages = workspacenav.Of(q)
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.detailView(c, s, q) }, 1000, 500)
	for range 3 {
		tt.Frame()
		got := q.fileBodyReadingValue().Code
		native, ok := q.fileBodyComponentPose()
		if !ok {
			t.Fatal("missing native pose")
		}
		first := native.Reading.Code.AnchorLine
		if first < 40 || got.AnchorLine < 40 || !reflect.DeepEqual(got.Selections, reading.Selections) {
			t.Fatalf("first detail frame lost saved reading: first=%d reading=%+v", first, got)
		}
	}
	if len(a.commands.order) != 0 {
		t.Fatal("restoration submitted a user command")
	}
}

func TestRestoredCodeReadingThroughWorkspaceStartup(t *testing.T) {
	a, p, wait := readingFixture(t)
	var body strings.Builder
	for i := range 240 {
		fmt.Fprintf(&body, "fixture line %03d version 8\n", i)
	}
	if err := os.WriteFile(filepath.Join(p.repo.Path, "fixture.txt"), []byte(body.String()), 0600); err != nil {
		t.Fatal(err)
	}
	creationGit(t, p.repo.Path, "add", "fixture.txt")
	creationGit(t, p.repo.Path, "commit", "-m", "Long source")
	refreshHistoryLoadFixture(t, a, p)
	readRun(t, a, wait, "page.refresh", cmdexec.Args{})
	readRun(t, a, wait, "history.search", cmdexec.Args{Kind: "message", Query: cmdexec.Text("")})
	readRun(t, a, wait, "history.select", cmdexec.Args{Mode: "replace", Commits: []string{p.repo.Head}})
	selected := wait(a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"fixture.txt"}`)))
	if selected.Status != "completed" {
		t.Fatalf("file.select: %+v files=%+v commit=%s head=%s query=%+v", selected.Error, p.files, p.commit.OID, p.repo.Head, p.timeline.Query())
	}
	readRun(t, a, wait, "file.view", cmdexec.Args{Mode: "source"})
	reading := p.fileBodyReadingValue().Code
	reading.Y, reading.AnchorLine = 897, 46
	reading.Selections = []editor.Selection{{Anchor: 1619, Head: 1619}}
	restoreBodySourceFixture(p, reading)
	a.loadWorkspace()
	a.resume.focus = pageFocusKey(p, "code")
	if err := a.persistPrefs(a.prefs); err != nil {
		t.Fatal(err)
	}
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	a.resume.store.Close()
	b := &App{}
	b.load()
	catalogLoadForTest(t, b)
	b.refreshTheme()
	queue := fileSelectionQueue(b)
	b.restore, b.restoreActive = b.prefs.OpenSessions, b.prefs.ActiveRepo
	b.pendingRestores = map[string]savedSession{}
	for _, saved := range b.restore {
		b.openQueue = append(b.openQueue, saved.Path)
		b.pendingRestores[saved.Path] = saved
	}
	b.nextOpen()
	t.Cleanup(func() {
		for _, s := range b.sessions.All() {
			s.stop()
		}
		if b.bindingFactory != nil {
			b.bindingFactory.Close()
		}
	})
	tt := ui.NewTester(b.view, 1380, 920)
	for b.openJob.Busy || len(b.openQueue) > 0 || b.current() != nil && (b.current().current().primaryJob.Busy || b.current().current().detailJob.Busy || b.current().current().fileJob.Busy) {
		if b.current() != nil {
			if err := b.checkpoint(true); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(workspacePath(), "session.json"))
			if err != nil {
				t.Fatal(err)
			}
			var checkpoint workspaceState
			if err := json.Unmarshal(raw, &checkpoint); err != nil {
				t.Fatal(err)
			}
			saved := checkpoint.Sessions[0].Pages[0]
			if saved.Commit != p.commit.OID || saved.Reading == nil || saved.Reading.Code == nil || saved.Reading.Code.AnchorLine != 46 {
				q := b.current().current()
				t.Fatalf("checkpoint during restoration lost installed snapshot: commit=%s reading=%+v listTarget=%v reading=%v", saved.Commit, saved.Reading, q.listTarget() != nil, q.detail.next.reading != nil)
			}
		}
		fileSelectionApply(t, queue)
		tt.Frame()
	}
	if b.current() == nil || !b.current().current().hasSource() {
		t.Fatal("workspace did not load saved source", b.error)
	}
	q := b.current().current()
	t.Logf("restored source after startup reads: %+v", q.fileBodyReadingValue().Code)
	for range 3 {
		tt.Frame()
		got := q.fileBodyReadingValue().Code
		native, ok := q.fileBodyComponentPose()
		if !ok {
			t.Fatal("missing native pose")
		}
		first := native.Reading.Code.AnchorLine
		if first < 40 || got.AnchorLine < 40 || !reflect.DeepEqual(got.Selections, reading.Selections) {
			t.Fatalf("workspace startup lost saved reading: first=%d reading=%+v", first, got)
		}
	}
	if len(b.commands.order) != 0 {
		t.Fatal("workspace startup replayed user commands")
	}
}

func TestRestoredWorkingDirectoryExpansionThroughWorkspaceStartup(t *testing.T) {
	a, history, wait := readingFixture(t)
	const folder = "deep/nested"
	const selected = folder + "/example-020.txt"
	for i := 1; i <= 30; i++ {
		path := filepath.Join(history.repo.Path, fmt.Sprintf("%s/example-%03d.txt", folder, i))
		if err := os.WriteFile(path, []byte("original\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	creationGit(t, history.repo.Path, "add", folder)
	creationGit(t, history.repo.Path, "commit", "-m", "Add files in one directory")
	for i := 1; i <= 30; i++ {
		path := filepath.Join(history.repo.Path, fmt.Sprintf("%s/example-%03d.txt", folder, i))
		if err := os.WriteFile(path, []byte("original\nworking change\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	readRun(t, a, wait, "workspace.open", cmdexec.Args{})
	readRun(t, a, wait, "file.select", cmdexec.Args{Path: selected})
	readRun(t, a, wait, "tree.expand", cmdexec.Args{Tree: "files", Target: folder, Expanded: cmdexec.Bool(false)})
	readRun(t, a, wait, "tree.expand", cmdexec.Args{Tree: "files", Target: folder, Expanded: cmdexec.Bool(true)})
	a.loadWorkspace()
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	a.resume.store.Close()

	b := &App{}
	b.load()
	catalogLoadForTest(t, b)
	b.refreshTheme()
	queue := fileSelectionQueue(b)
	b.restore, b.restoreActive = b.prefs.OpenSessions, b.prefs.ActiveRepo
	b.pendingRestores = map[string]savedSession{}
	for _, saved := range b.restore {
		b.openQueue = append(b.openQueue, saved.Path)
		b.pendingRestores[saved.Path] = saved
	}
	b.nextOpen()
	t.Cleanup(func() {
		for _, s := range b.sessions.All() {
			s.stop()
		}
		if b.bindingFactory != nil {
			b.bindingFactory.Close()
		}
	})
	view := ui.NewTester(b.view, 1380, 920)
	for b.openJob.Busy || len(b.openQueue) > 0 || b.current() != nil && (b.current().current().primaryJob.Busy || b.current().current().detailJob.Busy || b.current().current().fileJob.Busy || b.current().current().statsJob.Busy) {
		fileSelectionApply(t, queue)
		view.Frame()
	}
	if b.current() == nil {
		t.Fatal("workspace failed to open", b.error)
	}
	work := b.current().current()
	view.Frame()
	if work.kind != "working" || work.currentPath != selected || !work.hasDiff() || !work.files.Opened(folder) {
		t.Fatalf("working page did not restore file and directory: kind=%s path=%s open=%v error=%s", work.kind, work.currentPath, capturePage(work).OpenDirs, b.error)
	}
	position, anchor := work.fileTreeViewport()
	b.maintainExternalReads()
	externalDrain(t, b, work, queue)
	if !work.externalDirty {
		t.Fatal("initial observation did not schedule worktree revalidation")
	}
	b.maintainExternalReads()
	externalDrain(t, b, work, queue)
	view.Frame()
	gotPosition, gotAnchor := work.fileTreeViewport()
	if work.externalDirty || work.currentPath != selected || !work.hasDiff() || !work.files.Opened(folder) || gotPosition != position || gotAnchor != anchor {
		t.Fatalf("initial worktree revalidation changed file-tree reading: path=%s open=%v position=%+v anchor=%q, want %+v %q", work.currentPath, capturePage(work).OpenDirs, gotPosition, gotAnchor, position, anchor)
	}
	if len(b.commands.order) != 0 {
		t.Fatal("workspace startup replayed user commands")
	}
}

func TestPendingRestoredReadingSnapshotIsDetachedAndTargetBound(t *testing.T) {
	_, _, p := operationFixture(t)
	saved := savedPage{CurrentPath: "fixture.txt", SourceRev: "selected", Comparison: gitread.Comparison{Old: "parent", New: "selected"}, Preview: 1,
		Reading: &pageReading{Code: &stdreader.ReadingState{AnchorLine: 46, Selections: []editor.Selection{{Anchor: 10, Head: 20}}, FindScope: []editor.Selection{{Anchor: 0, Head: 20}}, Folds: [][2]int{{1, 4}}, GoToOrigin: &stdreader.ReadingOrigin{Y: 900}},
			Diff: &stdreader.DiffReadingState{Sides: [2]stdreader.ReadingState{{Selections: []editor.Selection{{Anchor: 1, Head: 2}}}, {}}, Revealed: [][2]int{{1, 4}}}, DiagramModes: map[string]string{"diagram": "source"}}}
	applyPageInputs(p, saved)
	v := captureReading(p)
	if v.Code == nil || v.Diff == nil || v.Code.AnchorLine != 46 {
		t.Fatal("pending installed reading was not captured")
	}
	v.Code.Selections[0].Anchor, v.Code.FindScope[0].Anchor, v.Code.Folds[0][0], v.Code.GoToOrigin.Y = 999, 999, 999, 999
	v.Diff.Sides[0].Selections[0].Anchor, v.Diff.Revealed[0][0] = 999, 999
	v.DiagramModes["diagram"] = "external"
	if saved.Reading.Code.Selections[0].Anchor != 10 || saved.Reading.Code.FindScope[0].Anchor != 0 || saved.Reading.Code.Folds[0][0] != 1 || saved.Reading.Code.GoToOrigin.Y != 900 || saved.Reading.Diff.Sides[0].Selections[0].Anchor != 1 || saved.Reading.Diff.Revealed[0][0] != 1 || saved.Reading.DiagramModes["diagram"] != "source" {
		t.Fatal("capture aliases the pending installed snapshot")
	}
	for name, change := range map[string]func(*page){
		"comparison": func(p *page) { p.Comparison.New = "replacement" },
		"path":       func(p *page) { p.currentPath = "other.txt" },
		"mode":       func(p *page) { p.mode = 1 },
		"side":       func(p *page) { p.Side = 1 },
		"scope":      func(p *page) { p.Scope = "worktree" },
		"revision":   func(p *page) { p.sourceRev = "replacement" },
	} {
		t.Run(name, func(t *testing.T) {
			q := newPage(p.repo, "history", "history")
			applyPageInputs(q, saved)
			change(q)
			if got := captureReading(q); got.Code != nil || got.Diff != nil || got.DiagramModes != nil {
				t.Fatal("pending reading crossed a replaced file target", got)
			}
		})
	}
}
