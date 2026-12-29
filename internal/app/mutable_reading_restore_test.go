package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/operation"
	"xggit/internal/stdreader"
	"xggit/internal/workspacenav"
	"xggit/internal/workspacesnapshot"

	"github.com/egoist/mygo/ui/editor"
)

func TestMutableReadingThroughWorkspaceRestore(t *testing.T) {
	for _, scope := range []string{"unstaged", "staged"} {
		for _, change := range []string{"same", "replaced", "shifted", "shortened", "legacy", "opposite-side"} {
			if scope == "staged" && change == "opposite-side" {
				continue
			}
			t.Run(scope+"/"+change, func(t *testing.T) {
				a, p, wait := readingFixture(t)
				dir := p.repo.Path
				write := func(text string) {
					t.Helper()
					if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(text), 0600); err != nil {
						t.Fatal(err)
					}
				}
				first := "target AAA text here\n"
				write(first)
				if scope == "staged" {
					creationGit(t, dir, "add", "README.md")
				}
				readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
				p = a.current().current()
				if scope == "staged" {
					readRun(t, a, wait, "comparison.configure", compareExample{Scope: scope})
				}
				readRun(t, a, wait, "file.select", fileSelectionInput{Page: p.ID(), Path: "README.md"})
				if p.fileBody.Text() != first || !p.hasDiff() {
					t.Fatal("missing working file", p.Scope(), p.SourceRevision(), p.fileBody.Text())
				}
				pose := p.fileBody.Reading()
				pos := stdreader.ReadingState{Selections: []editor.Selection{{Anchor: 7, Head: 10}}, Find: "needle", GoToText: "4", FindScope: []editor.Selection{{Anchor: 1, Head: 2}}, InSelection: true, AnchorLine: 1, Y: 17}
				pose.Code = pos
				pose.Diff.Sides[1] = pos
				pose.Diff.HasSelection = true
				pose.Diff.Y = 19
				p.fileBody = p.fileBody.WithReading(pose)
				p.installPageState(p.WithPreview(2))
				p.fileBody = p.fileBody.WithPanel(true, "saved filter", p.fileBody.Outline().Target()).Scrolled(p.fileBody.Outline().X(), 450, false)
				saved := roundTripViewerSession(t, a)
				if change == "legacy" { // Round-trip the v2 reading fields known to the previous build.
					reading := saved.Pages[saved.Active].Reading
					reading.SourceDigest, reading.DiffDigest = "", ""
				}
				next := first
				switch change {
				case "replaced", "legacy":
					next = "target BBB text here\n"
				case "shifted":
					next = "inserted line\n" + first
				case "shortened":
					next = "x\n"
				}
				if next != first {
					write(next)
					if scope == "staged" {
						creationGit(t, dir, "add", "README.md")
					}
				}
				if change == "opposite-side" {
					write("different INDEX base\n")
					creationGit(t, dir, "add", "README.md")
					write(first)
				}
				b, q := reopenViewerSession(t, dir, saved)
				if string(q.fileBody.Raw()) != next || q.ID() != p.ID() || b.commands.Len() != 0 {
					t.Fatalf("restore target: %s/%q %s", q.Scope(), q.fileBody.Raw(), b.error)
				}
				wantScroll := float32(0)
				if change == "same" || change == "opposite-side" {
					wantScroll = 450
				}
				if q.Preview() != 2 || q.fileBody.Outline().Y() != wantScroll || !q.fileBody.Outline().Open() || q.fileBody.Outline().Filter() != "saved filter" {
					t.Fatalf("restored Markdown viewport=%v want=%v, preview=%v filter=%q", q.fileBody.Outline().Y(), wantScroll, q.Preview(), q.fileBody.Outline().Filter())
				}
				got := q.fileBody.Reading()
				if got.Code.Find != "needle" || got.Code.GoToText != "4" || got.Diff.Sides[1].Find != "needle" {
					t.Fatal("reader drafts lost", got)
				}
				if change == "same" || change == "opposite-side" {
					if !reflect.DeepEqual(got.Code, pose.Code) {
						t.Fatal("stable source pose lost", got.Code)
					}
				} else if len(got.Code.Selections) != 0 || got.Code.InSelection || got.Code.Y != 0 {
					t.Fatal("old source coordinates applied to replacement text", got.Code)
				}
				if change == "same" {
					if !reflect.DeepEqual(got.Diff, pose.Diff) {
						t.Fatal("stable diff pose lost", got.Diff)
					}
				} else if got.Diff.HasSelection || len(got.Diff.Sides[1].Selections) != 0 || got.Diff.Y != 0 {
					t.Fatal("old diff coordinates applied to replacement patch", got.Diff)
				}
			})
		}
	}
}

func roundTripViewerSession(t *testing.T, a *App) savedSession {
	t.Helper()
	a.captureSessions()
	data, err := json.Marshal(checkpoints.session.Encoded(a.prefs.OpenSessions[0]))
	if err != nil {
		t.Fatal(err)
	}
	var wire workspacesnapshot.AppSavedSession
	if err = json.Unmarshal(data, &wire); err != nil {
		t.Fatal(err)
	}
	return checkpoints.session.Decoded(wire)
}

func reopenViewerSession(t *testing.T, dir string, saved savedSession) (*App, *page) {
	t.Helper()
	repo, err := gitread.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	queue := make(chan func(), 100)
	b := &App{prefs: defaults(), actions: operation.New(), startup: startupState{}.WithSessions([]savedSession{saved}), uiPost: func(fn func()) { queue <- fn }}
	s := &session{repo: repo, pages: workspacenav.Of(newPage(repo, "history", "history"))}
	b.sessions = workspacenav.Of(s)
	b.refreshTheme()
	t.Cleanup(s.stop)
	b.restoreSession(s)
	q := s.current()
	b.readRestoredPage(s, q)
	deadline := time.After(10 * time.Second)
	for q.primaryJob.Busy || q.detailJob.Busy || q.fileJob.Busy {
		checkpoint := pageSnapshot(q)
		original := saved.Pages[saved.Active].Reading
		if checkpoint.Reading == nil || checkpoint.Reading.SourceDigest != original.SourceDigest || checkpoint.Reading.DiffDigest != original.DiffDigest || checkpoint.Reading.PendingReveal != original.PendingReveal {
			t.Fatal("checkpoint lost or relabelled pending reading")
		}
		select {
		case fn := <-queue:
			fn()
		case <-deadline:
			t.Fatal("restore timed out")
		}
	}
	return b, q
}
