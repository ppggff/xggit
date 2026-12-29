package app

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/versions"
	"xggit/internal/operation"
	"xggit/internal/repocatalog"
	"xggit/internal/stdwidgets"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

func TestVersionFilesFixedRevisionOpenReuseAndRestore(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			a, origin, wait := readingFixture(t, format)
			s := a.current()
			tip := s.repo.Head
			readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
			if versionWindow(a).RevisionDraft != tip || versionWindow(a).Loaded {
				t.Fatal("opening scanned or chose wrong revision")
			}
			readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
			v := a.UIState().VersionFiles
			if !v.Loaded || v.Revision != tip || v.Count != 4 || len(v.Candidates) != 4 || len(v.Revision) != len(tip) {
				t.Fatal(v)
			}
			token := a.UIState().Token
			one := a.UIState()
			one.VersionFiles.Candidates[0].Path = "mutated"
			if a.UIState().Token != token || a.UIState().VersionFiles.Candidates[0].Path == "mutated" {
				t.Fatal("state query mutates or aliases")
			}
			readRun(t, a, wait, "navigation.files.filter", navigatorInput{Query: cmdexec.Text("dnf")})
			if got := a.UIState().VersionFiles; got.Matched != 1 || got.Selected != "deep/nested/你好 file.go" {
				t.Fatal(got)
			}
			bad := a.ExecuteUICommand(a.pageCommandRequest("navigation.files.select", `{"path":"README.md"}`))
			if bad.Status != "rejected" || versionWindow(a).Selected != "deep/nested/你好 file.go" {
				t.Fatal("invisible selection silently changed", bad)
			}
			readRun(t, a, wait, "navigation.files.filter", navigatorInput{Query: cmdexec.Text("other")})
			saved := a.versions.Save(a.versionsHost())
			encoded, _ := json.Marshal(saved)
			var copy versions.Saved
			json.Unmarshal(encoded, &copy)
			b := &App{prefs: defaults(), actions: operation.New()}
			b.sessions = workspacenav.Of(&session{repo: s.repo, pages: workspacenav.Of(newPage(s.repo, "history", "history"))})
			b.restoreVersions(copy)
			if got := b.UIState().VersionFiles; got.Loaded || got.Loading || got.Count != 0 || got.Query != "other" || got.Selected != "other.txt" || got.Revision != tip {
				t.Fatal("restore replayed or lost draft", got)
			}
			// Advancing HEAD after enumeration cannot retarget these immutable candidates.
			if err := os.WriteFile(filepath.Join(s.repo.Path, "later-only.txt"), []byte("later"), 0600); err != nil {
				t.Fatal(err)
			}
			for _, args := range [][]string{{"add", "later-only.txt"}, {"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-m", "Later"}} {
				out, err := exec.Command("git", append([]string{"-C", s.repo.Path}, args...)...).CombinedOutput()
				if err != nil {
					t.Fatal(string(out), err)
				}
			}
			readRun(t, a, wait, "navigation.files.activate", cmdexec.Empty{})
			p := s.current()
			if p == origin || p.Kind() != "file" || pageIdentityFor(p).Key != tip || p.timeline.Query().Path != "other.txt" || p.timeline.Len() != 2 {
				t.Fatal("opened moving HEAD or lost history", p.Kind(), pageIdentityFor(p).Key)
			}
			readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
			readRun(t, a, wait, "navigation.files.activate", cmdexec.Empty{})
			if s.current() != p || s.pages.Len() != 2 {
				t.Fatal("did not reuse exact page")
			}
			readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
			readRun(t, a, wait, "navigation.files.activate", tabExample{Kind: "blame"})
			if got := s.current(); got.Kind() != "blame" || got.SourceRevision() != tip || len(got.blame.Lines()) != 1 || got.blame.Lines()[0].Text != "new" {
				t.Fatal("wrong blame")
			}
			readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
			auxiliaryRun(t, a, "navigation.files.configure", tabExample{Revision: "HEAD"})
			readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
			if versionWindow(a).Revision == tip || versionWindow(a).Count != 5 {
				t.Fatal("explicit refresh did not resolve latest HEAD")
			}
		})
	}
}
func TestVersionFilesLateLoadCannotPublishAfterNewIntent(t *testing.T) {
	for _, mode := range []string{"cancel", "close", "revision", "page-away-back", "source"} {
		t.Run(mode, func(t *testing.T) {
			a, origin, wait := readingFixture(t)
			readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
			queue := make(chan func(), 100)
			a.uiPost = func(fn func()) { queue <- fn }
			r := a.ExecuteUICommand(a.pageCommandRequest("navigation.files.load", `{}`))
			if r.Status != "accepted" {
				t.Fatal(r)
			}
			var callback func()
			select {
			case callback = <-queue:
			case <-time.After(10 * time.Second):
				t.Fatal("query did not finish")
			}
			switch mode {
			case "cancel":
				a.invokeCommand("navigation.files.cancel", "test", cmdexec.Empty{})
			case "close":
				a.invokeCommand("navigation.files.close", "test", cmdexec.Empty{})
			case "revision":
				auxiliaryRun(t, a, "navigation.files.configure", tabExample{Revision: "HEAD~1"})
			case "source":
				registerCurrent(t, a)
			case "page-away-back":
				s := a.current()
				other := newPage(s.repo, "other", "history")
				s.pages.Append(other)
				a.invokeCommand("page.activate", "test", cmdexec.Address{Page: other.ID()})
				a.invokeCommand("page.activate", "test", cmdexec.Address{Page: origin.ID()})
			}
			callback()
			result, _ := a.UICommandResult(r.RequestID)
			if result.Status != "canceled" || versionWindow(a).Loaded || versionWindow(a).Count != 0 {
				t.Fatal("stale publication", mode, result, a.UIState().VersionFiles)
			}
		})
	}
}
func TestVersionFilesOpenFailureKeepsOriginAndRejectsStaleContext(t *testing.T) {
	a, origin, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	// Remove the loose file object from our owned fixture. Tree enumeration remains
	// valid; primary Blame must fail without publishing an empty page.
	blob, err := exec.Command("git", "-C", origin.repo.Path, "rev-parse", versionWindow(a).Revision+":other.txt").Output()
	if err != nil {
		t.Fatal(err)
	}
	oid := strings.TrimSpace(string(blob))
	if err := os.Remove(filepath.Join(origin.repo.Path, ".git/objects", oid[:2], oid[2:])); err != nil {
		t.Fatal(err)
	}
	r := wait(a.ExecuteUICommand(a.pageCommandRequest("navigation.files.activate", `{"path":"other.txt","kind":"blame"}`)))
	if r.Status != "failed" || a.current().current() != origin || a.current().pages.Len() != 1 {
		t.Fatal("failure replaced origin", r)
	}
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	registerCurrent(t, a)
	token := a.UIState().Token
	r = a.ExecuteUICommand(a.pageCommandRequest("navigation.files.activate", `{"path":"README.md"}`))
	if r.Status != "rejected" || a.UIState().Token != token {
		t.Fatal("stale source executed", r)
	}
}
func TestVersionFilesButtonsClearAndCloseUseCommands(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.filter", navigatorInput{Query: cmdexec.Text("other")})
	tt := ui.NewTester(func(c *ui.Context) { a.versionsView(c) }, 900, 650)
	if err := tt.Click("清除路径查询"); err != nil {
		t.Fatal(err)
	}
	if versionWindow(a).Query != "" || versionWindow(a).Matched != 4 || tt.HasText("清除路径查询") {
		t.Fatal("deferred clear failed")
	}
	if err := tt.Click("关闭版本文件选择"); err != nil || versionWindow(a).Open {
		t.Fatal(err)
	}
	records := a.actions.Snapshot()
	if records[len(records)-1].Command.ID != "navigation.files.close" {
		t.Fatal("button bypassed command")
	}
}
func TestVersionFilesRestoreCommandDraftDoesNotLoadOrActivate(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	for _, id := range []string{"navigation.files.load", "navigation.files.activate"} {
		a.selectPanelCommand(id)
		a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
		saved := a.snapshotCommandPanel()
		before := a.current().pages.Len()
		generation := a.current().versionFilesJob.Seq
		a.restoreCommandPanel(saved)
		if a.current().pages.Len() != before || a.current().versionFilesJob.Seq != generation || a.commandPanel.result.CommandID != "ui.state" {
			t.Fatal("restored command executed", id)
		}
	}
}

func TestVersionFilesEditsDuringLoadDoNotCancel(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	queue := make(chan func(), 100)
	a.uiPost = func(fn func()) { queue <- fn }
	r := a.ExecuteUICommand(a.pageCommandRequest("navigation.files.load", `{}`))
	var callback func()
	select {
	case callback = <-queue:
	case <-time.After(10 * time.Second):
		t.Fatal("query did not finish")
	}
	a.invokeCommand("navigation.files.filter", "test", navigatorInput{Query: cmdexec.Text("other")})
	a.invokeCommand("navigation.files.configure", "test", tabExample{Kind: "blame"})
	if !a.current().versionFilesJob.Busy {
		t.Fatal("local edit canceled enumeration")
	}
	callback()
	result, _ := a.UICommandResult(r.RequestID)
	if result.Status != "completed" || !versionWindow(a).Loaded || versionWindow(a).Matched != 1 || versionWindow(a).Kind != "blame" {
		t.Fatal(result, a.UIState().VersionFiles)
	}
}
func TestVersionFilesMovingRefRestoreUsesPathAnchor(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	auxiliaryRun(t, a, "navigation.files.configure", tabExample{Revision: "HEAD"})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.select", tabExample{Path: "other.txt"})
	saved := a.versions.Save(a.versionsHost())
	saved.Position = stdwidgets.ListPosition{Row: 49, Offset: 12}
	a.restoreVersions(saved)
	dir := a.current().repo.Path
	os.WriteFile(filepath.Join(dir, "000.txt"), []byte("new"), 0600)
	for _, args := range [][]string{{"add", "000.txt"}, {"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-m", "New"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
	}
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	if versionWindow(a).Selected != "other.txt" || versionWindow(a).Revision == saved.Revision || a.versions.State.Save().Position.Row == 49 {
		t.Fatal("old row index restored at new HEAD")
	}
}

func TestVersionFilesKeyboardAndTypedFilter(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	tt := ui.NewTester(func(c *ui.Context) { a.versionsView(c) }, 900, 650)
	before := versionWindow(a).Selected
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if versionWindow(a).Selected == before {
		t.Fatal("Down did not move from focused query")
	}
	tt.Type("other")
	tt.Frame()
	if versionWindow(a).Query != "other" || versionWindow(a).Selected != "other.txt" {
		t.Fatal("typed filter lost shared binding", versionWindow(a).Query, versionWindow(a).Selected)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	count := 0
	request := ""
	for _, r := range a.actions.Snapshot() {
		if r.Command != nil && r.Command.ID == "navigation.files.activate" {
			count++
			request = r.Command.RequestID
		}
	}
	if count != 1 {
		t.Fatal("Enter submitted more than once", count)
	}
	result, ok := a.UICommandResult(request)
	if !ok {
		t.Fatal("missing activation")
	}
	if got := wait(result); got.Status != "completed" {
		t.Fatal(got)
	}
	if versionWindow(a).Open || a.current().current().timeline.Query().Path != "other.txt" {
		t.Fatal("Enter did not open selected file")
	}
}

func TestVersionFilesQueryFocusWaitsForCommandPanel(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
	a.selectPanelCommand("navigation.files.load")
	a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
	focused := false
	tt := ui.NewTester(func(c *ui.Context) {
		a.versionsView(c)
		a.commandPanelView(c)
		focused = a.keyboardUI.InputFocused("version-files/query")
	}, 1000, 700)
	tt.Frame()
	if focused {
		t.Fatal("background picker stole focus from command panel")
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Frame()
	if !focused {
		t.Fatal("query did not receive focus after closing commands")
	}
}

func versionWindow(a *App) versions.Summary { return a.versions.State.Summary() }

// registerCurrent makes the repository in front another source of the catalog.
func registerCurrent(t *testing.T, a *App) {
	t.Helper()
	store, err := repocatalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	r, before := a.current().repo, versionsRepository{a, a.current()}.Source()
	if err := store.Update(store.Snapshot().Revision, nil, func(c *repocatalog.Catalog) error {
		execution := c.InternExecution(repocatalog.ExecutionProfile{Backend: repocatalog.LocalGit, Adapter: "local", Git: "/usr/bin/git"})
		_, err := c.RegisterObserved(repocatalog.Source{Kind: repocatalog.LocalGit, ExecutionID: execution, CanonicalIdentity: r.Identity(), TargetObserved: true, Local: &repocatalog.LocalLocation{Path: r.Path}}, []string{r.Location()})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	useCatalog(a, store)
	if (versionsRepository{a, a.current()}).Source() == before {
		t.Fatal("the source is the same")
	}
}
