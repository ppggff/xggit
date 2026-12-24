package app

import "xggit/internal/stdwidgets"

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"xggit/internal/versionfiles"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/operation"
)

func TestVersionFilesFixedRevisionOpenReuseAndRestore(t *testing.T) {
	for _, format := range []string{"sha1", "sha256"} {
		t.Run(format, func(t *testing.T) {
			a, origin, wait := readingFixture(t, format)
			s := a.current()
			tip := s.repo.Head
			readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
			if a.versionFiles.RevisionDraft != tip || a.versionFiles.Loaded {
				t.Fatal("opening scanned or chose wrong revision")
			}
			readRun(t, a, wait, "navigation.files.load", cmdexec.Args{})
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
			readRun(t, a, wait, "navigation.files.filter", cmdexec.Args{Query: cmdexec.Text("dnf")})
			if got := a.UIState().VersionFiles; got.Matched != 1 || got.Selected != "deep/nested/你好 file.go" {
				t.Fatal(got)
			}
			bad := a.ExecuteUICommand(a.pageCommandRequest("navigation.files.select", `{"path":"README.md"}`))
			if bad.Status != "rejected" || a.versionFiles.Selected != "deep/nested/你好 file.go" {
				t.Fatal("invisible selection silently changed", bad)
			}
			readRun(t, a, wait, "navigation.files.filter", cmdexec.Args{Query: cmdexec.Text("other")})
			saved := a.snapshotVersionFiles()
			encoded, _ := json.Marshal(saved)
			var copy savedVersionFiles
			json.Unmarshal(encoded, &copy)
			b := &App{prefs: defaults(), actions: operation.New()}
			b.sessions = workspacenav.Of(&session{repo: s.repo, pages: workspacenav.Of(newPage(s.repo, "history", "history"))})
			b.restoreVersionFiles(copy)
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
			readRun(t, a, wait, "navigation.files.activate", cmdexec.Args{})
			p := s.current()
			if p == origin || p.kind != "file" || navPageLocator(p) != tip || p.query.Path != "other.txt" || len(p.commits) != 2 {
				t.Fatal("opened moving HEAD or lost history", p.kind, navPageLocator(p))
			}
			readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
			readRun(t, a, wait, "navigation.files.activate", cmdexec.Args{})
			if s.current() != p || s.pages.Len() != 2 {
				t.Fatal("did not reuse exact page")
			}
			readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
			readRun(t, a, wait, "navigation.files.activate", cmdexec.Args{Kind: "blame"})
			if got := s.current(); got.kind != "blame" || got.sourceRev != tip || len(got.blame.Lines()) != 1 || got.blame.Lines()[0].Text != "new" {
				t.Fatal("wrong blame")
			}
			readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
			auxiliaryRun(t, a, "navigation.files.configure", cmdexec.Args{Revision: "HEAD"})
			readRun(t, a, wait, "navigation.files.load", cmdexec.Args{})
			if a.versionFiles.Revision == tip || a.versionFiles.CandidateCount() != 5 {
				t.Fatal("explicit refresh did not resolve latest HEAD")
			}
		})
	}
}
func TestVersionFilesLateLoadCannotPublishAfterNewIntent(t *testing.T) {
	for _, mode := range []string{"cancel", "close", "revision", "page-away-back", "source"} {
		t.Run(mode, func(t *testing.T) {
			a, origin, wait := readingFixture(t)
			readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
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
				a.invokeCommand("navigation.files.cancel", "test", cmdexec.Args{})
			case "close":
				a.invokeCommand("navigation.files.close", "test", cmdexec.Args{})
			case "revision":
				auxiliaryRun(t, a, "navigation.files.configure", cmdexec.Args{Revision: "HEAD~1"})
			case "source":
				a.versionFiles.Source = "changed"
			case "page-away-back":
				s := a.current()
				other := newPage(s.repo, "other", "history")
				s.pages.Append(other)
				a.invokeCommand("page.activate", "test", cmdexec.Args{Page: other.id})
				a.invokeCommand("page.activate", "test", cmdexec.Args{Page: origin.id})
			}
			callback()
			result, _ := a.UICommandResult(r.RequestID)
			if result.Status != "canceled" || a.versionFiles.Loaded || a.versionFiles.CandidateCount() != 0 {
				t.Fatal("stale publication", mode, result, a.UIState().VersionFiles)
			}
		})
	}
}
func TestVersionFilesOpenFailureKeepsOriginAndRejectsStaleContext(t *testing.T) {
	a, origin, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Args{})
	// Remove the loose file object from our owned fixture. Tree enumeration remains
	// valid; primary Blame must fail without publishing an empty page.
	c, err := a.versionFileCandidate("other.txt")
	if err != nil {
		t.Fatal(err)
	}
	blob, err := exec.Command("git", "-C", origin.repo.Path, "rev-parse", c.Target+":other.txt").Output()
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
	readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
	a.versionFiles.Source = "changed"
	token := a.UIState().Token
	r = a.ExecuteUICommand(a.pageCommandRequest("navigation.files.activate", `{"path":"README.md"}`))
	if r.Status != "rejected" || a.UIState().Token != token {
		t.Fatal("stale source executed", r)
	}
}
func TestVersionFilesButtonsClearAndCloseUseCommands(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Args{})
	readRun(t, a, wait, "navigation.files.filter", cmdexec.Args{Query: cmdexec.Text("other")})
	tt := ui.NewTester(func(c *ui.Context) { a.versionFilesView(c) }, 900, 650)
	if err := tt.Click("清除路径查询"); err != nil {
		t.Fatal(err)
	}
	if a.versionFiles.Query != "" || a.versionFiles.Total != 4 || tt.HasText("清除路径查询") {
		t.Fatal("deferred clear failed")
	}
	if err := tt.Click("关闭版本文件选择"); err != nil || a.versionFiles.Open {
		t.Fatal(err)
	}
	records := a.actions.Snapshot()
	if records[len(records)-1].Command.ID != "navigation.files.close" {
		t.Fatal("button bypassed command")
	}
}
func TestVersionFilesLiteralCommandPrefixAndVisibleCap(t *testing.T) {
	a := []versionfiles.Candidate{{ID: "1", Title: ">special.txt", Path: ">special.txt"}, {ID: "2", Title: "x.go", Path: "x.go"}}
	matches, n := versionfiles.Rank(a, ">")
	if n != 1 || matches[0].Item.Path != ">special.txt" {
		t.Fatal(matches, n)
	}
	for i := 0; i < 100; i++ {
		a = append(a, versionfiles.Candidate{ID: navID("path", string(rune(i+200))), Title: "match.go"})
	}
	matches, n = versionfiles.Rank(a, "match")
	if n != 100 || len(matches) != 50 {
		t.Fatal(n, len(matches))
	}
}
func TestVersionFilesRestoreCommandDraftDoesNotLoadOrActivate(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Args{})
	for _, id := range []string{"navigation.files.load", "navigation.files.activate"} {
		a.selectPanelCommand(id)
		a.commands.panel.open = true
		saved := a.snapshotCommandPanel()
		before := a.current().pages.Len()
		generation := a.current().versionFilesJob.Seq
		a.restoreCommandPanel(saved)
		if a.current().pages.Len() != before || a.current().versionFilesJob.Seq != generation || a.commands.panel.result.CommandID != "ui.state" {
			t.Fatal("restored command executed", id)
		}
	}
}

func TestVersionFilesEditsDuringLoadDoNotCancel(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
	queue := make(chan func(), 100)
	a.uiPost = func(fn func()) { queue <- fn }
	r := a.ExecuteUICommand(a.pageCommandRequest("navigation.files.load", `{}`))
	var callback func()
	select {
	case callback = <-queue:
	case <-time.After(10 * time.Second):
		t.Fatal("query did not finish")
	}
	a.invokeCommand("navigation.files.filter", "test", cmdexec.Args{Query: cmdexec.Text("other")})
	a.invokeCommand("navigation.files.configure", "test", cmdexec.Args{Kind: "blame"})
	if !a.current().versionFilesJob.Busy {
		t.Fatal("local edit canceled enumeration")
	}
	callback()
	result, _ := a.UICommandResult(r.RequestID)
	if result.Status != "completed" || !a.versionFiles.Loaded || a.versionFiles.Total != 1 || a.versionFiles.Kind != "blame" {
		t.Fatal(result, a.UIState().VersionFiles)
	}
}
func TestVersionFilesBoundsAndCancellation(t *testing.T) {
	files := make([]gitread.File, versionFileLimit+1)
	for i := range files {
		files[i] = gitread.File{Path: fmt.Sprintf("path/%06d.txt", i), Mode: "100644"}
	}
	candidates, _, err := prepareVersionFilesSnapshot(context.Background(), files, "r", "w", "s", "rev")
	if err == nil || candidates != nil {
		t.Fatal("published a truncated count-limited snapshot")
	}
	candidates, _, err = prepareVersionFilesSnapshot(context.Background(), []gitread.File{{Path: strings.Repeat("a", versionFilePathBytes+1), Mode: "100644"}}, "r", "w", "s", "rev")
	if err == nil || candidates != nil {
		t.Fatal("published a truncated byte-limited snapshot")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	candidates, _, err = prepareVersionFilesSnapshot(ctx, files, "r", "w", "s", "rev")
	if err != context.Canceled || candidates != nil {
		t.Fatal("canceled snapshot published", err)
	}
}
func TestVersionFilesMovingRefRestoreUsesPathAnchor(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
	auxiliaryRun(t, a, "navigation.files.configure", cmdexec.Args{Revision: "HEAD"})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Args{})
	readRun(t, a, wait, "navigation.files.select", cmdexec.Args{Path: "other.txt"})
	saved := a.snapshotVersionFiles()
	saved.Position = stdwidgets.ListPosition{Row: 49, Offset: 12}
	a.restoreVersionFiles(saved)
	dir := a.current().repo.Path
	os.WriteFile(filepath.Join(dir, "000.txt"), []byte("new"), 0600)
	for _, args := range [][]string{{"add", "000.txt"}, {"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-m", "New"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
	}
	readRun(t, a, wait, "navigation.files.load", cmdexec.Args{})
	if a.versionFiles.Selected != "other.txt" || a.versionFiles.Revision == saved.Revision || a.versionFiles.position.Row == 49 {
		t.Fatal("old row index restored at new HEAD")
	}
}

func TestVersionFilesKeyboardAndTypedFilter(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Args{})
	tt := ui.NewTester(func(c *ui.Context) { a.versionFilesView(c) }, 900, 650)
	before := a.versionFiles.Selected
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	if a.versionFiles.Selected == before {
		t.Fatal("Down did not move from focused query")
	}
	tt.Type("other")
	tt.Frame()
	if a.versionFiles.Query != "other" || a.versionFiles.Selected != "other.txt" {
		t.Fatal("typed filter lost shared binding", a.versionFiles.Query, a.versionFiles.Selected)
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
	if a.versionFiles.Open || a.current().current().query.Path != "other.txt" {
		t.Fatal("Enter did not open selected file")
	}
}

func TestVersionFilesQueryFocusWaitsForCommandPanel(t *testing.T) {
	a, _, wait := readingFixture(t)
	readRun(t, a, wait, "navigation.files.open", cmdexec.Args{})
	readRun(t, a, wait, "navigation.files.load", cmdexec.Args{})
	a.selectPanelCommand("navigation.files.load")
	a.commands.panel.open = true
	focused := false
	tt := ui.NewTester(func(c *ui.Context) {
		a.versionFilesView(c)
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
