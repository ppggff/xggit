package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/feature/workspace"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/workspacenav"
)

func TestMessageNativePoseSnapshotAndOldPressCannotCloseReopenedPanel(t *testing.T) {
	a, p, _ := readingFixture(t)
	// The panel's contract is the accepted loaded commit snapshot, independent
	// of later Git reads. A long snapshot exercises the actual native Scroll.
	{
		updatedCommit := p.Commit()
		updatedCommit.Message = "Long message\n\n" + strings.Repeat("a long accepted message line\n", 200)
		p.installPageState(p.WithCommit(updatedCommit))
	}
	themeRun(t, a, "message.open", tabExample{Target: p.CommitID()})
	tt := ui.NewTester(a.commitMessageView, 900, 600)
	body, ok := tt.Find("提交信息正文")
	if !ok {
		t.Fatal("missing actual message body")
	}
	tt.Scroll(body.X+body.W-15, body.Y+body.H/2, 0, 800)
	tt.Frame()
	wanted := a.messageReadingValue().Y
	if wanted < 100 {
		t.Fatal("native message scroll failed", wanted)
	}
	close, ok := tt.Find("关闭")
	if !ok {
		t.Fatal("missing close")
	}
	x, y := close.X+close.W/2, close.Y+close.H/2
	tt.Press(x, y)
	themeRun(t, a, "panel.close", panelExample{Panel: "message"})
	themeRun(t, a, "message.open", tabExample{Target: p.CommitID()})
	roots := a.commands.Len()
	tt.Frame()
	tt.Release(x, y)
	if !a.messagePanel.Open() || a.commands.Len() != roots || a.messageReadingValue().Y != wanted {
		t.Fatal("old press acquired reopened panel", a.error, a.messageReadingValue(), wanted)
	}
	if a.resume == nil {
		a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
	}
	raw, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Panels.MessageY != wanted || saved.Panels.MessageCommit.Message != a.messagePanel.Commit().Message {
		t.Fatal("final native pose not saved")
	}
	b := &App{prefs: defaults(), resume: &workspaceRuntime{panels: &saved.Panels}}
	b.restorePanels()
	ui.NewTester(b.commitMessageView, 900, 600).Frame()
	if b.messageReadingValue().Y != wanted || b.messagePanel.Summary() != a.messagePanel.Summary() || b.commands.Len() != 0 {
		t.Fatal("message snapshot replayed or lost reading", b.messageReadingValue(), wanted, b.error)
	}
}
func TestPageHeaderTabsAndNarrowMenuUseStablePages(t *testing.T) {
	for _, tc := range []struct {
		name   string
		width  int
		narrow bool
	}{{"wide", 1100, false}, {"two-fitting-tabs", 500, false}, {"narrow", 185, true}} {
		t.Run(tc.name, func(t *testing.T) {
			a, _, wait := readingFixture(t)
			readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("e")})
			s := a.current()
			target := s.current()
			first := s.pages.At(0)
			tt := ui.NewTester(func(c *ui.Context) { a.pageHeaderView(c, s) }, tc.width, 100)
			tt.Frame()
			for _, wanted := range []*page{first, target} {
				roots := a.commands.Len()
				clicked := wanted
				if tc.narrow {
					clicked = s.current()
				}
				if err := tt.Click(a.pageTitle(clicked)); err != nil {
					t.Fatal(err)
				}
				if tc.narrow {
					if len(tt.Menu()) != 2 {
						t.Fatal("missing narrow page selector", tt.Menu())
					}
					if err := tt.ChooseMenuItem(a.pageTitle(wanted)); err != nil {
						t.Fatal(err)
					}
				}
				if s.current() != wanted || a.commands.Len() != roots+1 || len(tt.Menu()) != 0 {
					t.Fatal("tab click did not directly activate its page", a.error, tt.Menu())
				}
				result := mustUICommandResult(t, a, a.commands.LatestID())
				if result.CommandID != "page.activate" || result.Status != "completed" || len(result.Receipts) == 0 {
					t.Fatal("missing actual activation", result.Status, result.Error)
				}
			}
			if tc.narrow {
				if err := tt.Click(a.pageTitle(target)); err != nil {
					t.Fatal(err)
				}
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: first.ID()})
				tt.Frame()
				roots := a.commands.Len()
				if err := tt.ChooseMenuItem(a.pageTitle(target)); err != nil {
					t.Fatal(err)
				}
				if s.current() != first || a.commands.Len() != roots {
					t.Fatal("old narrow menu acquired a new page frame", a.error)
				}
			}
		})
	}
}
func TestTagNativePoseSameDocumentInstallationAndIndependentSnapshot(t *testing.T) {
	a, _, wait := readingFixture(t)
	recentTagGit(t, a, "tag", "-a", "long-info", "-m", strings.Repeat("Tag annotation line\n", 250))
	s := a.current()
	refs, err := s.repo.Refs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	s.refs = refs
	readRun(t, a, wait, "tag.open", tabExample{Target: "refs/tags/long-info"})
	p := s.current()
	tt := ui.NewTester(func(c *ui.Context) { a.tagView(c, s, p) }, 700, 350)
	tt.Scroll(670, 200, 0, 900)
	tt.Frame()
	wanted := p.tagReadingValue().Y
	if wanted < 100 {
		t.Fatal("native Tag scroll failed", wanted)
	}
	state := a.UIState().Repositories[0].Pages[s.pages.Index()]
	if !state.PrimaryReady || state.HistoryState != "loaded" {
		t.Fatal("accepted Tag not queryable as ready", state.PrimaryReady, state.HistoryState)
	}
	roots := a.commands.Len()
	restorePageReading(p, &pageReading{TagY: 25})
	p.captureTagComponentPose()
	if p.tag.Reading().Y != 25 || a.commands.Len() != roots {
		t.Fatal("old native pose overwrote installed snapshot", p.tag.Reading().Y)
	}
	tt.Frame()
	tt.Frame()
	if p.tagReadingValue().Y != 25 {
		t.Fatal("same document did not install new pose", p.tagReadingValue())
	}
	saved := capturePage(p)
	b := &App{prefs: defaults()}
	dest := newPage(p.repo, "restored", "tag")
	owner := &session{repo: p.repo, pages: workspacenav.Of(dest)}
	b.sessions = workspacenav.Of(owner)
	q := fileSelectionQueue(b)
	dest.awaitRestore(&saved)
	b.readRestoredPage(owner, dest)
	for dest.primaryJob.Busy {
		fileSelectionApply(t, q)
	}
	ui.NewTester(func(c *ui.Context) { b.tagView(c, owner, dest) }, 700, 350).Frame()
	if !tagShown(dest) || dest.tagContent.Info().OID != p.tagContent.Info().OID || dest.tagReadingValue().Y != 25 || b.commands.Len() != 0 || b.prefs.NavigatorRecent.Len() != 0 {
		t.Fatal("Tag snapshot lost fixed target/pose or replayed", b.error, dest.tagReadingValue())
	}
	owner.stop()
}

func TestTagNativeSaveFailureRetainsActualPoseAndOldDurableSnapshot(t *testing.T) {
	a, _, wait := readingFixture(t)
	recentTagGit(t, a, "tag", "-a", "saved-info", "-m", strings.Repeat("Saved Tag annotation\n", 250))
	s := a.current()
	refs, err := s.repo.Refs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	s.refs = refs
	readRun(t, a, wait, "tag.open", tabExample{Target: "refs/tags/saved-info"})
	p := s.current()
	ensureUndoStorage(t, a)
	tt := ui.NewTester(func(c *ui.Context) { a.tagView(c, s, p) }, 700, 350)
	tt.Scroll(670, 200, 0, 600)
	tt.Frame()
	first := p.tagReadingValue().Y
	if first < 100 {
		t.Fatal("native Tag did not scroll", first)
	}
	if err = a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(workspacePath(), "session.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	tt.Scroll(670, 200, 0, 300)
	tt.Frame()
	latest := p.tagReadingValue().Y
	if latest <= first {
		t.Fatal("later primitive pose did not advance", latest, first)
	}
	roots := a.commands.Len()
	if err = os.Chmod(workspacePath(), 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(workspacePath(), 0700) })
	failed := a.checkpoint(true)
	after, err := os.ReadFile(path)
	if failed == nil || err != nil || !bytes.Equal(before, after) || p.tagReadingValue().Y != latest || a.commands.Len() != roots {
		t.Fatal("save failure lost pose, old durable state, or invented a user root", failed, err)
	}
	if err = os.Chmod(workspacePath(), 0700); err != nil {
		t.Fatal(err)
	}
	if err = a.checkpoint(true); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, page := range saved.Sessions[0].Pages {
		if page.PageID == p.ID() {
			found = page.Reading != nil && page.Reading.TagY == latest
		}
	}
	if !found || a.commands.Len() != roots {
		t.Fatal("same-pose retry did not persist exact accepted reading")
	}
}
func TestPageHeaderOldClosePressCannotAcquireAnotherPage(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("e")})
	s := a.current()
	original := s.current()
	tt := ui.NewTester(func(c *ui.Context) { a.pageHeaderView(c, s) }, 1100, 100)
	close, ok := tt.Find("关闭当前页面")
	if !ok {
		t.Fatal("missing actual close")
	}
	x, y := close.X+close.W/2, close.Y+close.H/2
	tt.Press(x, y)
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: s.pages.At(0).ID()})
	roots, pages := a.commands.Len(), s.pages.Len()
	tt.Frame()
	tt.Release(x, y)
	if a.commands.Len() != roots || s.pages.Len() != pages || s.pages.At(1) != original {
		t.Fatal("old header press closed replacement target", a.error)
	}
}

func TestPageHeaderTabPressCannotAcquireRebuiltSameIDPage(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("e")})
	s := a.current()
	target := s.current()
	main := s.pages.At(0)
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: main.ID()})
	ensureUndoStorage(t, a)
	tt := ui.NewTester(func(c *ui.Context) { a.pageHeaderView(c, s) }, 1100, 100)
	tt.Frame()
	tab, ok := tt.Find(a.pageTitle(target))
	if !ok {
		t.Fatal("missing actual inactive tab")
	}
	x, y := tab.X+tab.W/2, tab.Y+tab.H/2
	tt.Press(x, y)
	if s.current() != main {
		t.Fatal("fixture tab activated before release")
	}
	readRun(t, a, wait, "page.close", cmdexec.Address{Page: target.ID()})
	readRun(t, a, wait, "history.undo", cmdexec.Empty{})
	var rebuilt *page
	for _, p := range s.pages.All() {
		if p.ID() == target.ID() {
			rebuilt = p
		}
	}
	if rebuilt == nil {
		t.Fatal("Undo did not restore target")
	}
	if s.current() != main {
		readRun(t, a, wait, "page.activate", cmdexec.Address{Page: main.ID()})
	}
	if rebuilt == target || rebuilt.commandInstance == target.commandInstance || rebuilt.Title() != target.Title() {
		t.Fatalf("replacement fixture samePointer=%v instance=%d/%d title=%q/%q", rebuilt == target, rebuilt.commandInstance, target.commandInstance, rebuilt.Title(), target.Title())
	}
	roots := a.commands.Len()
	tt.Frame()
	tt.Release(x, y)
	if s.current() != main || a.commands.Len() != roots {
		t.Fatal("old tab press acquired replaced incarnation", a.error, a.commands.Len()-roots)
	}
}
