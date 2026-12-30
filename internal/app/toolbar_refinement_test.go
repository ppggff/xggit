package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/feature/files"
	"xggit/internal/feature/settings"
	"xggit/internal/gitread"
	"xggit/internal/preferences"
	"xggit/internal/titlebar"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestToolbarUsageSettingsAndRestoreDoNotReplay(t *testing.T) {
	a, s, _ := operationFixture(t)
	_, wait := gitSettingQueue(t, a)
	defer a.logs.Release()
	a.loadWorkspace()
	defer a.resume.store.Close()
	before := a.UIState().Token
	for _, id := range []string{"diagnostics.open", "settings.open", "diagnostics.open"} {
		got := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
		if got.Status == "accepted" {
			got = wait(got.RequestID)
		}
		if got.Status != "completed" {
			t.Fatal(got)
		}
	}
	if a.prefs.ToolbarUsage["diagnostics.open"].Count != 2 || a.UIState().Token == before {
		t.Fatal("usage missing", a.prefs.ToolbarUsage)
	}
	rank := settings.Ranked(a.prefs.Values())
	if len(rank) != 3 || rank[2].ID != "diagnostics.open" || !rank[2].Recent || rank[0].ID != "settings.open" {
		t.Fatal(rank)
	}
	for _, bad := range []string{`{"count":"6"}`, `{"count":3}`, `{"count":"-1"}`, `{}`} {
		got := a.ExecuteUICommand(a.pageCommandRequest("toolbar.configure", bad))
		if got.Status != "rejected" || a.prefs.ToolbarSlots != 3 {
			t.Fatal(got)
		}
	}
	got := a.ExecuteUICommand(a.pageCommandRequest("toolbar.configure", `{"count":"5"}`))
	if got.Status != "completed" || a.UIState().Layout.ToolbarSlots != 5 {
		t.Fatal(got)
	}
	installSettingsViewFixture(a)
	two := 2
	editForm(a, func(f *preferences.Form) { f.ToolbarSlots = &two })
	snapshot := a.UIState()
	*snapshot.Drafts.Settings.ToolbarSlots = 4
	if *settingsForm(a).ToolbarSlots != 2 {
		t.Fatal("state query aliases live draft")
	}
	a.logs.Close()
	saved, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	b := &App{}
	b.load()
	if b.prefs.ToolbarSlots != 5 || !reflect.DeepEqual(a.prefs.ToolbarUsage, b.prefs.ToolbarUsage) {
		t.Fatal("preferences not durable")
	}
	var state workspaceState
	if err := json.Unmarshal(saved, &state); err != nil {
		t.Fatal(err)
	}
	b.resume = &workspaceRuntime{panels: &state.Panels}
	b.restorePanels()
	if !b.settings.State.Open() || settingsForm(b).ToolbarSlots == nil || *settingsForm(b).ToolbarSlots != 2 || b.prefs.ToolbarSlots != 5 || b.commands.Len() != 0 {
		t.Fatal("draft applied or command replayed")
	}
	if !reflect.DeepEqual(a.prefs.ToolbarUsage, b.prefs.ToolbarUsage) {
		t.Fatal("restore changed ranking")
	}
	// Older settings drafts have no count: applying them preserves the saved value.
	old := preferences.Form{}
	if b.prefs.Values().With(old).ToolbarSlots != 5 {
		t.Fatal("legacy draft overwrote setting")
	}
	showSettings(a, false)
	installSettingsViewFixture(a)
	editForm(a, func(f *preferences.Form) { f.ToolbarSlots = &two })
	if r := a.ExecuteUICommand(a.pageCommandRequest("settings.apply", `{}`)); r.Status != "completed" || a.prefs.ToolbarSlots != 2 {
		t.Fatal(r)
	}
	if s.pages.Len() == 0 {
		t.Fatal("toolbar altered repository pages")
	}
}

func TestToolbarOnlyLearnsEligibleCommandsAndStaysFixed(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.refreshTheme()
	if len(a.prefs.ToolbarUsage) != 0 {
		t.Fatal("unsafe commands learned")
	}
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.titleBarView(c, 1380) }, 1380, 80)
	tt.SetTitleBar(ui.TitleBar{Left: 69, Height: 32})
	settleKeyboard(tt)
	visible := func() map[string]ui.Rect {
		out := map[string]ui.Rect{}
		for _, item := range settings.Openers() {
			if rect, ok := tt.Find("快捷入口 · " + item.Title); ok {
				out[item.ID] = rect
			}
		}
		return out
	}
	original := visible()
	tt.Move(1200, 16)
	settleKeyboard(tt)
	if r := a.ExecuteUICommand(a.pageCommandRequest("operations.open", `{}`)); r.Status != "completed" || len(presentationFacts(r, "titlebar.usage.saved")) != 1 {
		t.Fatal(r.Status, r.Error)
	}
	settleKeyboard(tt)
	if !reflect.DeepEqual(original, visible()) {
		t.Fatal("toolbar moved under pointer")
	}
	tt.Move(1200, 70)
	settleKeyboard(tt)
	if !reflect.DeepEqual(original, visible()) {
		t.Fatal("fixed toolbar moved after leaving")
	}
	// Unknown and malformed persisted usage cannot enter the eligible pool.
	a.prefs.ToolbarUsage = map[string]titlebar.Use{"repo.close": {Count: 999}, "settings.open": {Count: ^uint32(0), Last: ^uint64(0)}}
	a.prefs.ToolbarUsage = titlebar.Normalize(settings.OpenerIDs(), a.prefs.ToolbarUsage)
	if len(a.prefs.ToolbarUsage) != 1 || a.prefs.ToolbarUsage["settings.open"].Count != 1000000 {
		t.Fatal(a.prefs.ToolbarUsage)
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("settings.open", `{}`)); r.Status != "completed" {
		t.Fatal(r.Status, r.Error)
	}
	if a.prefs.ToolbarUsage["settings.open"].Last > 10 {
		t.Fatal("serial not compacted")
	}
}

func TestRepoTabMenuClosesTheClickedRepository(t *testing.T) {
	a, first, _ := operationFixture(t)
	a.loadWorkspace()
	defer a.resume.store.Close()
	r := &gitread.Repo{Path: "/second", Common: "/second/.git"}
	second := &session{repo: r, pages: workspacenav.Of(newPage(r, "history", "history")), commandEpoch: historyCommandIdentity.Add(1)}
	a.sessions.Append(second)
	tt := ui.NewTester(func(c *ui.Context) { a.titleBarView(c, 1100) }, 1100, 80)
	tab, _ := tt.Find(repoName(second))
	tt.Move(tab.X+tab.W/2, tab.Y+tab.H/2)
	tt.Frame()
	for _, label := range []string{"关闭仓库", "关闭当前仓库"} {
		if _, ok := tt.Find(label); ok {
			t.Fatal("tab shows a close button", label)
		}
	}
	if err := tt.RightClick(repoName(second)); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("关闭仓库"); err != nil {
		t.Fatal(err)
	}
	if a.current() != first || a.sessions.Len() != 1 {
		t.Fatal("menu closed the active repository instead of the clicked one", a.error)
	}
	if err := tt.RightClick(repoName(first)); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("关闭当前仓库"); err != nil {
		t.Fatal(err)
	}
	if a.current() != nil {
		t.Fatal("repo remained open")
	}
	records := a.actions.Snapshot()
	if len(records) != 2 || records[0].Command == nil || records[0].Command.ID != "repo.close" || records[1].Command == nil || records[1].Command.ID != "repo.close" {
		t.Fatal(records)
	}
}

func TestDetailModePendingRetainsAppliedReadingAndCancel(t *testing.T) {
	a, p, wait := readingFixture(t)
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.detailView(c, a.current(), p) }, 900, 500)
	settleKeyboard(tt)
	oldPath, oldBody, oldTree := p.CurrentPath(), p.fileBody.Model(), p.files.Tree().Roots()[0]
	result := a.ExecuteUICommand(a.pageCommandRequest("detail.mode", `{"mode":"tree"}`))
	if result.Status != "accepted" || p.detail.Next().ModeFor(p.Mode()) != 1 || p.Mode() != 0 {
		t.Fatal(result, p.Mode())
	}
	settleKeyboard(tt)
	if tt.HasText("更新详情…") || p.CurrentPath() != oldPath || p.fileBody.Model() != oldBody || p.files.Tree().Roots()[0] != oldTree {
		t.Fatal("tree read replaced existing view")
	}
	saved := capturePage(p)
	if saved.Mode != 0 {
		t.Fatal("saved unapplied mode")
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("page.cancel", `{}`)); r.Status != "completed" || p.detail.Next().Mode != nil || p.Mode() != 0 || p.CurrentPath() != oldPath {
		t.Fatal(r)
	}
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	if p.Mode() != 1 || p.files.Directory() == nil || p.detail.Next().Mode != nil || p.CurrentPath() != oldPath {
		t.Fatal("tree not committed atomically")
	}
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "changes"})
	if p.Mode() != 0 || p.files.Directory() != nil {
		t.Fatal("changes mode kept directory")
	}
	// A failed target mode keeps the applied list and reader.
	oldPath, oldBody = p.CurrentPath(), p.fileBody.Model()
	p.files = p.files.WithoutKept() // Make the target perform a real metadata read.
	a.prefs.GitExecutable = filepath.Join(t.TempDir(), "missing-git")
	failed := wait(a.ExecuteUICommand(a.pageCommandRequest("detail.mode", `{"mode":"tree"}`)))
	if failed.Error == nil || len(presentationFacts(failed, "reading.failed")) != 1 {
		t.Fatal("missing actual mode failure", failed.Status, failed.Error)
	}
	if p.detail.Next().Mode != nil || p.CurrentPath() != oldPath || p.fileBody.Model() != oldBody || p.Mode() != 0 {
		t.Fatal("mode failure erased last success")
	}
}

func TestLazyDirectoryPendingDoesNotMoveOutline(t *testing.T) {
	a, _, p := operationFixture(t)
	a.refreshTheme()
	p.installPageState(p.WithMode(1))
	{
		updatedComparison := p.Comparison()
		updatedComparison.New = "fixed"
		p.installPageState(p.WithComparison(updatedComparison))
	}
	model := files.NewDirectory(files.Read{Key: treeKey(p)})
	model = model.WithFolder("", []gitread.File{{Path: "dir", Mode: "040000"}, {Path: "file.go"}})
	p.files = p.files.WithDirectory(model, p.Mode() == 1)
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.filesView(c, p) }, 300, 400)
	settleKeyboard(tt)
	before, _ := tt.Find("状态")
	p.files = p.files.Opening("dir")
	p.treeJob.Busy = true
	p.editFilesReading(func(r *files.Reading) { r.Folder = "dir" })
	settleKeyboard(tt)
	after, _ := tt.Find("状态")
	if before != after || tt.HasText("读取目录…") {
		t.Fatal("loading inserted a row", before, after)
	}
	if tt.HasText("取消目录读取") || !newShellProgressTester(t, a).HasText("读取目录") {
		t.Fatal("directory progress did not move to the shell")
	}
}

func TestBlameMatchesCodeDensityTabsAndWhitespace(t *testing.T) {
	a, s, p := operationFixture(t)
	a.refreshTheme()
	p.installPageState(p.WithKind("blame"))
	p.installPageState(p.WithPath("sample.go"))
	showBlameLines(p, []gitread.BlameLine{{Line: 1, Text: "\tfirst", Author: "A"}, {Line: 2, Text: "\tsecond", Author: "B"}, {Line: 3, Text: "tail"}})
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.blameView(c, s, p) }, 900, 400)
	settleKeyboard(tt)
	one, ok := tt.Find("    first")
	two, ok2 := tt.Find("    second")
	if !ok || !ok2 || two.Y-one.Y != a.prefs.FontSize*1.5 {
		t.Fatal("blame density does not match editor", one, two, ok, ok2)
	}
	// Presentation expansion never modifies attribution source bytes.
	if p.blame.Lines()[0].Text != "\tfirst" {
		t.Fatal("source changed")
	}
}

func TestToolbarLegacyPrefsDefaultAndZero(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	if err := os.WriteFile(prefPath(), []byte(`{"FontSize":13,"TabSize":4}`), 0600); err != nil {
		t.Fatal(err)
	}
	a := &App{}
	a.load()
	if a.prefs.ToolbarSlots != 3 {
		t.Fatal("legacy default", a.prefs.ToolbarSlots)
	}
	a.prefs.ToolbarSlots = 0
	a.save()
	b := &App{}
	b.load()
	if len(settings.Ranked(b.prefs.Values())) != 0 || b.prefs.ToolbarSlots != 0 {
		t.Fatal("zero not retained")
	}
	data, _ := json.Marshal(b.UIState())
	if !bytes.Contains(data, []byte(`"toolbarSlots":0`)) {
		t.Fatal("state hides zero")
	}
}

func TestToolbarLearnsAsyncPanelOpenBeforeReadCompletes(t *testing.T) {
	a, _, _ := operationFixture(t)
	queue := make(chan func(), 10)
	a.uiPost = func(fn func()) { queue <- fn }
	defer logFollow(a).Stop()
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.open", `{}`))
	if r.Status != "accepted" || !a.logs.State.Open() || a.prefs.ToolbarUsage["diagnostics.open"].Count != 1 {
		t.Fatal("async opener not learned", r, a.prefs.ToolbarUsage)
	}
	fn := <-queue
	fn()
	r, _ = a.UICommandResult(r.RequestID)
	if r.Status != "completed" || a.prefs.ToolbarUsage["diagnostics.open"].Count != 1 {
		t.Fatal("opener counted twice", r)
	}
}

func TestDetailModeShallowAndExecutorBindingCancellation(t *testing.T) {
	a, p, wait := readingFixture(t)
	oldPath, oldBody := p.CurrentPath(), p.fileBody.Model()
	a.bindingFactory.Close()
	r := wait(a.ExecuteUICommand(a.pageCommandRequest("detail.mode", `{"mode":"tree"}`)))
	if r.Status != "canceled" || p.detail.Next().Mode != nil || p.Mode() != 0 || p.CurrentPath() != oldPath || p.fileBody.Model() != oldBody {
		t.Fatal("binding cancellation left pending mode", r)
	}
	a.bindingFactory = nil
	{
		updatedCommit := p.Commit()
		updatedCommit.Shallow = true
		p.installPageState(p.WithCommit(updatedCommit))
	}
	{
		updatedComparison := p.Comparison()
		updatedComparison.Old = ""
		p.installPageState(p.WithComparison(updatedComparison))
	}
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "changes"})
	if p.Mode() != 0 || p.detail.Next().Mode != nil || !strings.Contains(p.info.Notice(), "浅克隆边界") {
		t.Fatal("shallow boundary kept pending mode")
	}
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	if p.Mode() != 1 || p.files.Directory() == nil || p.detail.Next().Mode != nil {
		t.Fatal("shallow file tree no longer opens")
	}
}

func TestDetailModeNavigationCancelsPendingMode(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	// Navigate the same history page between two real commits before starting
	// a mode request. Its queued result must not change the previous commit.
	cs, err := p.repo.History(t.Context(), gitread.Query{Tips: []string{p.repo.Head}})
	if err != nil || len(cs) < 2 {
		t.Fatal(err)
	}
	p.timeline = p.timeline.WithQuery(gitread.Query{Tips: []string{p.repo.Head}})
	p.timeline = p.timeline.WithCommits(cs)
	readRun(t, a, wait, "history.locate", historyMenuInput{Target: cs[1].OID})
	s.navigation = pushVisit(s.navigation, currentVisit(p))
	readRun(t, a, wait, "history.locate", historyMenuInput{Target: cs[0].OID})
	s.navigation = pushVisit(s.navigation, currentVisit(p))
	r := a.ExecuteUICommand(a.pageCommandRequest("detail.mode", `{"mode":"tree"}`))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	nav := a.ExecuteUICommand(a.pageCommandRequest("navigation.back", `{}`))
	nav = wait(nav)
	if nav.Status != "completed" || p.detail.Next().Mode != nil || p.Mode() != 0 || p.CommitID() != cs[1].OID {
		t.Fatal("navigation replayed mode request", nav, p.Mode(), p.CommitID())
	}
}

func TestToolbarSlotGeometryAndBlameFontRange(t *testing.T) {
	for _, width := range []int{640, 757, 1100} {
		for _, slots := range []int{0, 1, 3, 5} {
			a := navFixture()
			a.refreshTheme()
			a.prefs.ToolbarSlots = slots
			a.current().repo.Branch = strings.Repeat("long-branch/", 15)
			a.sessions.Append(&session{repo: &gitread.Repo{Path: "/other-long-repository", Common: "/other/.git"}})
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.titleBarView(c, float32(width)) }, width, 80)
			tt.SetLocale("en")
			tt.SetTitleBar(ui.TitleBar{Left: 90, Right: 120, Height: 42})
			settleKeyboard(tt)
			for _, label := range []string{"Open", "Quick navigation", "Application menu"} {
				r, ok := tt.Find(label)
				if !ok || r.X < 90 || r.X+r.W > float32(width-120) {
					t.Fatal(width, slots, label, r)
				}
			}
		}
	}
	for _, size := range []float32{9, 13, 20, 30} {
		a, s, p := operationFixture(t)
		a.refreshTheme()
		a.prefs.FontSize = size
		p.installPageState(p.WithKind("blame"))
		p.installPageState(p.WithPath("range.go"))
		showBlameLines(p, []gitread.BlameLine{{Line: 1, Text: "first", Author: "Author"}, {Line: 2, Text: "second", Author: "Author"}})
		tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.blameView(c, s, p) }, 900, 400)
		settleKeyboard(tt)
		one, ok := tt.Find("first")
		two, ok2 := tt.Find("second")
		if !ok || !ok2 || two.Y-one.Y != size*1.5 {
			t.Fatal(size, one, two)
		}
	}
}
