package app

import (
	"crypto/sha256"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/operation"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

// Exercise full-width identities through the actual command/worker/restore
// chain. Capability detection alone cannot catch a truncated parent or blame ID.
func TestSHA256ReadingCommandsAndRestoration(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	a, history, wait := readingFixture(t, "sha256")
	root := history.repo.Path
	fingerprint := func() map[string][32]byte {
		t.Helper()
		out := map[string][32]byte{}
		if err := filepath.WalkDir(root, func(name string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			var body []byte
			if entry.Type()&os.ModeSymlink != 0 {
				var target string
				target, err = os.Readlink(name)
				body = []byte(target)
			} else {
				body, err = os.ReadFile(name)
			}
			if err == nil {
				rel, _ := filepath.Rel(root, name)
				out[rel] = sha256.Sum256(body)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := fingerprint()
	if history.repo.Capabilities.ObjectFormat != "sha256" || len(history.repo.EmptyTree) != 64 || len(history.CommitID()) != 64 || history.ParentCount() != 1 || len(history.Commit().Parents[0]) != 64 {
		t.Fatal("history lost full object IDs", history.repo.Capabilities, history.Commit())
	}
	tip := history.CommitID()
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	if history.Comparison().New != tip || history.Comparison().Old != history.Commit().Parents[0] || !history.hasDiff() || string(history.fileBody.Raw()) != "new\n" {
		t.Fatal("diff has wrong versions or content", history.Comparison())
	}
	frame := ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); a.fileView(c, a.current(), history) }, 1000, 500)
	frame.Frame()
	readRun(t, a, wait, "detail.mode", compareExample{Mode: "tree"})
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "deep/nested/你好 file.go"})
	if history.CurrentPath() != "deep/nested/你好 file.go" || string(history.fileBody.Raw()) != "package main\n" {
		t.Fatal("lazy tree lost path or content")
	}
	readRun(t, a, wait, "file.history", tabExample{Path: "other.txt", Revision: tip})
	fileHistory := a.current().current()
	if fileHistory.Kind() != "file" || fileHistory.SourceRevision() != tip || fileHistory.timeline.Len() != 2 {
		t.Fatal("file history lost the fixed version", fileHistory.SourceRevision(), fileHistory.timeline.Len())
	}
	readRun(t, a, wait, "file.blame", tabExample{Path: "other.txt", Revision: tip})
	blame := a.current().current()
	readRun(t, a, wait, "blame.select", searchExample{Line: "1"})
	if len(blame.blame.Lines()) != 1 || blame.blame.Lines()[0].OID != tip || blame.blame.Lines()[0].Text != "new" {
		t.Fatal("blame lost attribution", blame.blame.Lines())
	}
	// The workspace records the displayed visit each frame, as in the native UI.
	frame = ui.NewTester(a.view, 1100, 800)
	settleKeyboard(frame)
	readRun(t, a, wait, "blame.open", cmdexec.Empty{})
	settleKeyboard(frame)
	readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
	if a.current().current() != blame || blame.blame.SelectedLine() != 1 {
		t.Fatal("return lost the source blame row")
	}
	query := "new"
	readRun(t, a, wait, "code.search", historyExample{Query: &query})
	search := a.current().current()
	readRun(t, a, wait, "search.select", searchExample{Path: "other.txt", Line: "1"})
	search.timeline = search.timeline.WithDraft(search.timeline.Draft().WithText("unsubmitted SHA-256 draft"))
	readRun(t, a, wait, "search.open", cmdexec.Empty{})
	if opened := a.current().current(); opened.SourceRevision() != tip || opened.CurrentPath() != "other.txt" || string(opened.fileBody.Raw()) != "new\n" {
		t.Fatal("search opened another version", opened.SourceRevision(), opened.CurrentPath())
	}
	readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
	if a.current().current() != search || search.timeline.Draft().Text() != "unsubmitted SHA-256 draft" {
		t.Fatal("search draft did not survive return")
	}
	// Persist a real blame page, then re-read it in a fresh App. No user command
	// is replayed and the 64-character source identity must survive serialization.
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: blame.ID()})
	a.captureSessions()
	encoded, err := json.Marshal(a.prefs.OpenSessions)
	if err != nil {
		t.Fatal(err)
	}
	var saved []savedSession
	if err = json.Unmarshal(encoded, &saved); err != nil {
		t.Fatal(err)
	}
	queue := make(chan func(), 100)
	b := &App{prefs: defaults(), actions: operation.New(), startup: startupState{}.WithSessions(saved), uiPost: func(fn func()) { queue <- fn }}
	s := &session{repo: history.repo, pages: workspacenav.Of(newPage(history.repo, "history", "history"))}
	b.sessions = workspacenav.Of(s)
	t.Cleanup(s.stop)
	b.restoreSession(s)
	p := s.current()
	b.readRestoredPage(s, p)
	deadline := time.After(10 * time.Second)
	for p.primaryJob.Busy {
		select {
		case fn := <-queue:
			fn()
		case <-deadline:
			t.Fatal("restore timed out")
		}
	}
	if p.primaryJob.Err != "" || p.SourceRevision() != tip || len(p.blame.Lines()) != 1 || p.blame.Lines()[0].OID != tip || p.blame.SelectedLine() != 1 || b.commands.Len() != 0 {
		t.Fatal("restore lost identity or replayed a command", p.primaryJob.Err, p.SourceRevision(), p.blame.Lines(), b.commands.Len())
	}
	if !reflect.DeepEqual(before, fingerprint()) {
		t.Fatal("read chain changed repository files")
	}
}
