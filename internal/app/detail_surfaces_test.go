package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/searchterm"

	"github.com/egoist/mygo/ui"
)

func TestDetailSummaryHoverTogglesCommitInfo(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	tt := ui.NewTester(func(c *ui.Context) { a.detailView(c, s, p) }, 1000, 550)
	title, ok := tt.Find(p.CommitSubject())
	if !ok {
		t.Fatal("missing commit summary")
	}
	buttonBounds := func(label string) (ui.Rect, bool) {
		button, found := tt.AccessByRole(ui.RoleButton, label)
		return button.Bounds, found
	}
	fixed, ok := buttonBounds("完整信息")
	if !ok || fixed.X <= title.X+title.W {
		t.Fatal("missing the toolbar info button")
	}
	roots := a.commands.Len()
	tt.Move(title.X+title.W/2, title.Y+title.H/2)
	tt.Frame()
	inline, ok := buttonBounds("完整信息")
	if !ok || inline.X < title.X+title.W || inline.X-title.X-title.W > 12 || inline.X >= fixed.X || a.commands.Len() != roots {
		t.Fatal("hover did not show the button immediately after the title", title, inline, fixed)
	}
	info, _ := tt.AccessByRole(ui.RoleButton, "完整信息")
	if inline.W != fixed.W || info.Description != "" {
		t.Fatal("inline info must use the same icon size without a tooltip", info)
	}
	click := func(box ui.Rect) {
		t.Helper()
		x, y := box.X+box.W/2, box.Y+box.H/2
		tt.Move(x, y)
		tt.Press(x, y)
		tt.Release(x, y)
		tt.Frame()
	}
	click(inline)
	if !p.info.Info() || a.commands.Len() != roots+1 {
		t.Fatal("inline button did not open the commit information", a.error)
	}
	if r := mustUICommandResult(t, a, a.commands.RequestID(roots)); r.CommandID != "layout.panel" || r.Status != "completed" {
		t.Fatal(r)
	}
	closeButton, ok := buttonBounds("收起信息")
	if !ok || closeButton.X >= fixed.X {
		t.Fatal("inline button did not update to match the open state", closeButton)
	}
	info, _ = tt.AccessByRole(ui.RoleButton, "收起信息")
	if closeButton.W != fixed.W || info.Description != "" {
		t.Fatal("expanded inline info must retain the icon without a tooltip", info)
	}
	tt.Move(10, 525)
	tt.Frame()
	if current, ok := buttonBounds("收起信息"); !ok || current.X != fixed.X || !p.info.Info() || a.commands.Len() != roots+1 {
		t.Fatal("moving into the body did not dismiss only the inline button", current)
	}
	tt.Move(title.X+title.W/2, title.Y+title.H/2)
	tt.Frame()
	closeButton, ok = buttonBounds("收起信息")
	if !ok || closeButton.X >= fixed.X {
		t.Fatal("inline button did not return", closeButton)
	}
	click(closeButton)
	if p.info.Info() || a.commands.Len() != roots+2 {
		t.Fatal("inline button did not close the commit information", a.error)
	}
}

func TestDetailCommitInfoHeightSharesByTabKind(t *testing.T) {
	a, p, _ := readingFixture(t)
	ensureUndoStorage(t, a)
	s := a.current()
	tt := ui.NewTester(func(c *ui.Context) { a.detailView(c, s, p) }, 1000, 590)
	if err := tt.Click("完整信息"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	body, ok := tt.Find("完整提交信息正文")
	split, ready := tt.Find("layout-resize/commit-info")
	if !ok || !ready {
		t.Fatal("commit information split is missing")
	}
	x, y := split.X+split.W/2, body.Y+body.H+.5
	roots := a.commands.Len()
	tt.Press(x, y)
	tt.Move(x, y+55)
	tt.Frame()
	if during, _ := tt.Find("完整提交信息正文"); during.H <= body.H || a.commands.Len() != roots || a.layoutSize("commit-info", p) != 0 {
		t.Fatal("drag should preview the height without committing", during, body, a.error)
	}
	tt.Release(x, y+55)
	settleKeyboard(tt)
	height := a.layoutSize("commit-info", p)
	if height <= body.H || a.commands.Len() != roots+1 {
		t.Fatal("release did not apply one resize", height, body, a.error)
	}
	if r := mustUICommandResult(t, a, a.commands.RequestID(roots)); r.CommandID != "layout.resize" || r.Status != "completed" || len(r.Receipts) != 1 {
		t.Fatal(r)
	}
	if state := a.UIState(); state.Repositories[0].Pages[0].CommitInfoHeight != height {
		t.Fatal("commit information height missing from public state")
	}
	tt.SetSize(1000, 325)
	settleKeyboard(tt)
	if smaller, _ := tt.Find("完整提交信息正文"); smaller.H >= height ||
		a.commands.Len() != roots+1 || a.layoutSize("commit-info", p) != height {
		t.Fatal("fitting a short window changed the saved height", smaller, height)
	}
	saved := readTabLayoutFixtureWorkspace(t)
	restarted := &App{}
	restarted.restoreTabLayouts(saved.TabLayouts, saved.ActiveRepo, saved.Sessions, saved.SourceReadings)
	other := &gitread.Repo{Path: t.TempDir()}
	if restarted.layoutSize("commit-info", newPage(other, "history", "history")) != height ||
		restarted.layoutSize("commit-info", newPage(other, "file history", "file")) != 0 {
		t.Fatal("new repository lost the shared height or another tab kind inherited it")
	}
}

func TestDetailNativeInfoPoseInstallSwitchAndSnapshotWithoutReplay(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	{
		updatedCommit := p.Commit()
		updatedCommit.Message = strings.Repeat("long accepted commit metadata line\n", 160)
		p.installPageState(p.WithCommit(updatedCommit))
	}
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginWorkspaceFrame()
		defer a.endWorkspaceFrame(c)
		a.detailView(c, s, s.current())
	}, 1000, 550)
	if err := tt.Click("完整信息"); err != nil {
		t.Fatal(err)
	}
	if !p.info.Info() {
		t.Fatal("semantic info command did not publish")
	}
	body, ok := tt.Find("完整提交信息正文")
	if !ok {
		t.Fatal("missing info scroll")
	}
	tt.Scroll(body.X+body.W-20, body.Y+body.H/2, 0, 900)
	tt.Frame()
	wanted := p.infoReadingValue().Y
	if wanted < 100 {
		t.Fatal("native info did not scroll", wanted)
	}
	saved := capturePage(p)
	if saved.Reading.InfoY != wanted || !saved.InfoOpen {
		t.Fatal("last native pose lost")
	}
	before := a.commands.Len()
	q := newPage(p.repo, "rebuilt", "history")
	q.installPageState(q.WithCommit(p.Commit()))
	q.installPageState(q.WithComparison(p.Comparison()))
	applyPageInputs(q, saved)
	restorePageReading(q, saved.Reading)
	s.pages.Replace(s.pages.Index(), q)
	tt.Frame()
	if q.infoReadingValue().Y != wanted || a.commands.Len() != before {
		t.Fatal("snapshot replayed or lost info", q.infoReadingValue(), a.error)
	}
	// A same-object install invalidates the old source before another UI draw.
	restorePageReading(q, &pageReading{savedInfoPosition: savedInfoPosition{InfoY: 80}})
	if q.infoReadingValue().Y != 80 {
		t.Fatal("old pose overrode install")
	}
	tt.Frame()
	if q.infoReadingValue().Y != 80 {
		t.Fatal("new native info ignored install", q.infoReadingValue())
	}
	// Hiding and repainting the panel does not create another user root.
	readRun(t, a, wait, "layout.panel", panelExample{Panel: "commit-info", Visible: cmdexec.Bool(false)})
	tt.Frame()
	before = a.commands.Len()
	tt.Frame()
	if a.commands.Len() != before {
		t.Fatal("paint created root")
	}
}

func TestDetailSnapshotPreferencesAreProjectedWithoutMutatingDisplayedState(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	rememberDetail(p)
	d := p.detail.shown
	p.detail.PendingDetail = p.detail.ExpectSelection(true)
	p.info = p.info.WithInfo(true)
	p.files = p.files.WithHidden(true)
	p.info = p.info.WithFocused(true)
	tt := ui.NewTester(func(c *ui.Context) { a.detailView(c, s, p) }, 1000, 550)
	tt.Frame()
	if d.info.Info() || d.files.Hidden() || d.info.Focused() || !p.info.Info() || !p.files.Hidden() || !p.info.Focused() {
		t.Fatal("display snapshot became preference mirror")
	}
	if _, ok := tt.Find("完整提交信息正文"); !ok {
		t.Fatal("live info preference was not projected")
	}
	before := a.commands.Len()
	if err := tt.Click("收起信息"); err != nil {
		t.Fatal(err)
	}
	if a.commands.Len() != before {
		t.Fatal("disabled old metadata executed against pending selection")
	}
}

func TestDetailPendingSelectionArchivesLatestPoseToOriginalDisplayedDocument(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	s := a.current()
	{
		updatedCommit := p.Commit()
		updatedCommit.Message = strings.Repeat("accepted original metadata line\n", 160)
		p.installPageState(p.WithCommit(updatedCommit))
	}
	rememberDetail(p)
	p.info = p.info.WithInfo(true)
	tt := ui.NewTester(func(c *ui.Context) { a.detailView(c, s, p) }, 1000, 550)
	body, ok := tt.Find("完整提交信息正文")
	if !ok {
		t.Fatal("missing info")
	}
	tt.Scroll(body.X+body.W-20, body.Y+body.H/2, 0, 900)
	tt.Frame()
	wanted := p.infoReadingValue().Y
	if wanted < 100 {
		t.Fatal("native info did not scroll")
	}
	old := p.detail.shown
	r := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(1)}})
	if r.Status != "accepted" || displayedDetailPage(p) != p || !detailTargetPending(p) {
		t.Fatal("fixture did not enter new-target placeholder")
	}
	tt.Frame()
	if old.infoReadingValue().Y != wanted {
		t.Fatal("pending snapshot lost final original pose", old.infoReadingValue(), wanted)
	}
	if p.infoReadingValue().Y == wanted {
		t.Fatal("old pose was assigned to replacement commit")
	}
	r = finishHistorySelection(t, a, queue, r)
	if r.Status != "completed" {
		t.Fatal(r.Status, r.Error)
	}
	tt.Frame()
	if p.infoReadingValue().Y == wanted {
		t.Fatal("late old pose acquired completed replacement")
	}
}

func TestDetailFrozenMenuAndOldInfoPressRejectReplacedTarget(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	s := a.current()
	tt := ui.NewTester(func(c *ui.Context) { a.detailView(c, s, p) }, 1000, 550)
	if err := tt.Click("提交"); err != nil {
		t.Fatal(err)
	}
	if len(tt.Menu()) == 0 {
		t.Fatal("missing real commit menu")
	}
	r := selectHistory(t, a, p, historyChoiceInput{Mode: "replace", Commits: []string{p.timeline.ID(1)}})
	r = finishHistorySelection(t, a, queue, r)
	if r.Status != "completed" {
		t.Fatal(r.Status, r.Error)
	}
	tt.Frame()
	before := a.commands.Len()
	if err := tt.ChooseMenuItem("复制完整 message"); err != nil {
		t.Fatal(err)
	}
	if a.commands.Len() != before || tt.Clipboard() != "" {
		t.Fatal("old menu acquired new commit")
	}
	a.error = ""
	tt.Frame()
	button, ok := tt.Find("完整信息")
	if !ok {
		t.Fatal("missing info button")
	}
	x, y := button.X+button.W/2, button.Y+button.H/2
	tt.Press(x, y)
	restorePageReading(p, &pageReading{savedInfoPosition: savedInfoPosition{InfoY: 73}})
	tt.Frame()
	before = a.commands.Len()
	tt.Release(x, y)
	if p.info.Info() || a.commands.Len() != before {
		t.Fatal("old native press survived same-object install")
	}
}

func TestDetailNativeMenusPublishActualClipboardFavoriteAndParentTarget(t *testing.T) {
	a, p, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	s := a.current()
	tt := ui.NewTester(func(c *ui.Context) { a.detailView(c, s, p) }, 1000, 550)
	if err := tt.Click("提交"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("复制完整 message"); err != nil || tt.Clipboard() != p.Commit().Message {
		t.Fatal("actual metadata copy", err, a.error)
	}
	r := mustUICommandResult(t, a, a.commands.LatestID())
	if r.CommandID != "clipboard.copy" || len(presentationFacts(r, "clipboard.written")) != 1 {
		t.Fatal("no actual clipboard fact")
	}
	if err := tt.Click("提交"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("收藏 / 取消收藏"); err != nil {
		t.Fatal(err)
	}
	if bookmark.Index(a.prefs.Stars[s.repo.Identity()], bookmark.Bookmark{Kind: "commit", Target: p.CommitID()}) < 0 {
		t.Fatal("favorite menu did not persist target", a.error)
	}
	readRun(t, a, wait, "layout.panel", panelExample{Panel: "commit-info", Visible: cmdexec.Bool(true)})
	tt.Frame()
	parent := p.ParentAt(0)
	if err := tt.Click("父提交 " + parent); err != nil {
		t.Fatal(err)
	}
	last := a.commands.LatestID()
	r = wait(mustUICommandResult(t, a, last))
	if r.CommandID != "history.locate" || r.Status != "completed" || s.current().CommitID() != parent {
		t.Fatal("parent link changed original main history target", r.CommandID, r.Status, r.Error, s.current().CommitID(), parent, a.error, a.commands.Len())
	}
}

func TestDetailNativeSplitCommitsOnceAndSaveFailureKeepsAppliedSize(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	tt := ui.NewTester(func(c *ui.Context) { a.detailView(c, s, p) }, 1000, 550)
	settleKeyboard(tt)
	// The SDK split separator is the keyboard target between files and body.
	split, ok := tt.Find("layout-resize/files")
	if !ok {
		t.Fatal("missing actual files split")
	}
	x, y := split.X+a.prefs.Files+.5, split.Y+split.H/2
	before := a.commands.Len()
	size := a.prefs.Files
	tt.Press(x, y)
	tt.Move(x+35, y)
	tt.Frame()
	if a.commands.Len() != before || a.prefs.Files != size {
		t.Fatal("drag preview wrote business")
	}
	tt.Release(x+55, y)
	settleKeyboard(tt)
	if a.commands.Len() != before+1 || a.prefs.Files <= size {
		t.Fatal("release missing actual resize", a.error, a.prefs.Files, size)
	}
	r := mustUICommandResult(t, a, a.commands.LatestID())
	if r.CommandID != "layout.resize" || len(r.Receipts) != 1 {
		t.Fatal("resize fact missing")
	}
	stored, err := os.ReadFile(prefPath())
	if err != nil {
		t.Fatal(err)
	}
	var saved prefs
	if err = json.Unmarshal(stored, &saved); err != nil || saved.Files != a.prefs.Files {
		t.Fatal("preferred size not saved", err)
	}
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err = os.WriteFile(blocked, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XGGIT_STATE_DIR", blocked)
	size = a.prefs.Files
	before = a.commands.Len()
	tt.Key(0, ui.KeyRight)
	settleKeyboard(tt)
	r = mustUICommandResult(t, a, a.commands.LatestID())
	if a.commands.Len() != before+1 || r.Status != "failed" || len(r.Receipts) != 0 || a.prefs.Files != size {
		t.Fatal("failed persistence applied native candidate", r.Status, a.error)
	}
	count := a.commands.Len()
	tt.SetSize(480, 420)
	settleKeyboard(tt)
	if a.prefs.Files != size || a.commands.Len() != count {
		t.Fatal("window fit was saved")
	}
}

func TestDetailInfoCloseUndoAndFailedCheckpointRetainFinalNativePose(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	creationGit(t, p.repo.Path, "commit", "--allow-empty", "-m", strings.Repeat("long durable commit information\n", 160))
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	readRun(t, a, wait, "history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("")})
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{p.repo.Head}})
	readRun(t, a, wait, "results.open", cmdexec.Address{Page: p.ID()})
	p = s.current()
	if s.pages.Index() == 0 {
		t.Fatal("missing closable result page")
	}
	readRun(t, a, wait, "layout.panel", panelExample{Panel: "commit-info", Visible: cmdexec.Bool(true)})
	ensureUndoStorage(t, a)
	tt := ui.NewTester(func(c *ui.Context) {
		a.beginWorkspaceFrame()
		defer a.endWorkspaceFrame(c)
		a.detailView(c, s, s.current())
	}, 1000, 550)
	body, ok := tt.Find("完整提交信息正文")
	if !ok {
		t.Fatal("missing info")
	}
	tt.Scroll(body.X+body.W-20, body.Y+body.H/2, 0, 600)
	tt.Frame()
	first := p.infoReadingValue().Y
	if first < 100 {
		t.Fatal("native info did not scroll")
	}
	if err := a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(workspacePath(), "session.json")
	durable, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tt.Scroll(body.X+body.W-20, body.Y+body.H/2, 0, 300)
	tt.Frame()
	latest := p.infoReadingValue().Y
	roots := a.commands.Len()
	if latest <= first {
		t.Fatal("latest pose did not advance")
	}
	if err = os.Chmod(workspacePath(), 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(workspacePath(), 0700) })
	failed := a.checkpoint(true)
	after, err := os.ReadFile(path)
	if failed == nil || err != nil || !bytes.Equal(durable, after) || p.infoReadingValue().Y != latest || a.commands.Len() != roots {
		t.Fatal("save failure lost pose/durable state or created root", failed, err)
	}
	if err = os.Chmod(workspacePath(), 0700); err != nil {
		t.Fatal(err)
	}
	if err = a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	id := p.ID()
	readRun(t, a, wait, "page.close", cmdexec.Address{Page: id})
	readRun(t, a, wait, "history.undo", cmdexec.Empty{})
	p = s.current()
	if p.ID() != id || !p.info.Info() {
		t.Fatal("Undo did not restore page info")
	}
	roots = a.commands.Len()
	tt.Frame()
	if p.infoReadingValue().Y != latest || a.commands.Len() != roots {
		t.Fatal("Undo mount replayed or lost info", p.infoReadingValue(), latest, a.error)
	}
	// A cold independent snapshot installation rebuilds Git data without
	// replaying the command that opened, toggled, or scrolled the panel.
	saved := capturePage(p)
	q := newPage(p.repo, p.Title(), p.Kind())
	applyPageInputs(q, saved)
	q.awaitRestore(&saved)
	s.pages.Replace(s.pages.Index(), q)
	queue := fileSelectionQueue(a)
	tt.Frame()
	for q.primaryJob.Busy || q.detailJob.Busy || q.fileJob.Busy {
		fileSelectionApply(t, queue)
		tt.Frame()
	}
	if q.infoReadingValue().Y != latest || a.commands.Len() != roots || !q.info.Info() {
		t.Fatal("cold install replayed or lost info", q.infoReadingValue(), latest, a.error)
	}
}

func TestDetailNativeIdentityStashAndWorkingControlsShareSemanticImplementations(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	tt := ui.NewTester(func(c *ui.Context) { a.detailView(c, s, s.current()) }, 1100, 550)
	if err := tt.RightClick(p.Commit().Author); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("复制邮箱"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != p.Commit().Identity().Email {
		t.Fatal("identity copy used wrong accepted role", a.error)
	}
	if err := tt.RightClick(p.Commit().Author); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("在新标签页搜索此身份"); err != nil {
		t.Fatal(err)
	}
	r := wait(mustUICommandResult(t, a, a.commands.LatestID()))
	identity := s.current()
	if r.CommandID != "identity.search" || r.Status != "completed" || identity == p || identity.timeline.Query().Kind != "作者" || identity.timeline.Query().Text != searchterm.Identity(p.Commit().Author, p.Commit().Identity().Email) {
		t.Fatal("identity menu did not apply original role/query", r.Status, r.Error, a.error)
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	creationStash(t, a, p)
	readRun(t, a, wait, "stash.open", tabExample{Target: s.stashes[0].Name})
	tt.Frame()
	stash := s.current()
	if err := tt.Click("已暂存"); err != nil {
		t.Fatal(err)
	}
	r = wait(mustUICommandResult(t, a, a.commands.LatestID()))
	tt.Frame()
	if r.CommandID != "comparison.configure" || r.Status != "completed" || stash.info.Part() != 1 || capturePage(stash).StashPart != 1 {
		t.Fatal("native stash candidate did not become actual applied part", r.Status, r.Error, a.error)
	}
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	tt.Frame()
	working := s.current()
	if err := tt.Click("未跟踪"); err != nil {
		t.Fatal(err)
	}
	r = wait(mustUICommandResult(t, a, a.commands.LatestID()))
	tt.Frame()
	if r.CommandID != "comparison.configure" || r.Status != "completed" || working.Scope() != "untracked" || capturePage(working).Scope != "untracked" {
		t.Fatal("native working scope did not publish actual target", r.Status, r.Error, a.error)
	}
}
