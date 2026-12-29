package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
	"time"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/external"
	"xggit/internal/gitread"
	"xggit/internal/stdreader"
	"xggit/internal/stdwidgets"
	"xggit/internal/workingcommentread"
)

func externalDrain(t *testing.T, a *App, p *page, q chan func()) {
	t.Helper()
	for a.current().externalJob.Busy || p.primaryJob.Busy || p.detailJob.Busy || p.fileJob.Busy {
		fileSelectionApply(t, q)
	}
}
func TestExternalHistoryPreservesDraftSelectionBodyAndReading(t *testing.T) {
	a, p, q := historyReadFixture(t)
	a.prefs.HistoryBatch = 1
	s := a.current()
	{
		nextQuery := p.timeline.Query()
		nextQuery.Text = ""
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Kind = ""
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsent draft").WithFilter(gitread.HistoryFilter{Path: "unsent path"}))
	p.restoreHistoryPosition(stdwidgets.ListPosition{Row: 1, Offset: 3})
	originalBody := p.fileBody.Model()
	original := capturePage(p)
	commands := a.commands.Count()
	locSeq := s.locateJob.Seq
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	if p.externalDirty {
		a.maintainExternalReads()
		externalDrain(t, a, p, q)
	}
	// A real external commit moves HEAD, while the selected immutable commit stays.
	if err := os.WriteFile(filepath.Join(p.repo.Path, "new.txt"), []byte("external\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "new.txt"}, {"-c", "commit.gpgsign=false", "commit", "-m", "external update"}} {
		if out, e := exec.Command("git", append([]string{"-C", p.repo.Path}, args...)...).CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
	}
	s.external = s.external.CheckAt(time.Time{})
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	if !p.externalDirty {
		t.Fatal("external HEAD did not invalidate history")
	}
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	got := capturePage(p)
	if p.externalDirty || p.timeline.Len() != 3 || got.Commit != original.Commit || got.TopCommit != original.TopCommit || got.SearchText != original.SearchText || !reflect.DeepEqual(got.Inputs, original.Inputs) || p.fileBody.Model() != originalBody || a.commands.Count() != commands || s.locateJob.Seq != locSeq {
		t.Fatalf("preservation mismatch dirty=%v count=%d old=%+v got=%+v", p.externalDirty, p.timeline.Len(), original, got)
	}
}
func TestExternalHistoryRejectsLateDraftAndPanelChange(t *testing.T) {
	for _, change := range []string{"draft", "panel"} {
		t.Run(change, func(t *testing.T) {
			a, p, q := historyReadFixture(t)

			p.externalDirty = true
			original := p.fileBody.Model()
			a.maintainExternalReads()
			if !p.primaryJob.Busy || p.listTarget() != nil {
				t.Fatal("auto read interfered with command restore state")
			}
			if change == "draft" {
				p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("newer unsent"))
			} else {
				p.files = p.files.WithHidden(!p.files.Hidden())
			}
			externalDrain(t, a, p, q)
			if !p.externalDirty || p.fileBody.Model() != original {
				t.Fatal("late result published")
			}
			if change == "draft" && p.timeline.Draft().Text() != "newer unsent" {
				t.Fatal("draft overwritten")
			}
		})
	}
}
func TestExternalWorkingRepeatedEditAndFailedReadPreserveBody(t *testing.T) {
	a, p, q := historyReadFixture(t)
	s := a.current()
	p.installPageState(p.WithKind("working"))
	p.installPageState(p.WithComparison(gitread.Comparison{New: "WORKTREE", Scope: "unstaged"}))
	p.installPageState(p.WithScope("unstaged"))
	path := filepath.Join(p.repo.Path, "README.md")
	for i, body := range []string{"first external edit\n", "second external edit\n"} {
		var expected stdreader.DiffReadingState
		if i == 1 {
			expected = p.fileBody.Reading().Diff
			expected.Y = 29
			expected.Sides[1].Find = "unsent-find"
			expected.Sides[1].FindOpen = true
			restoreBodyDiffFixture(p, expected)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if !s.external.Checked().IsZero() {
			s.external = s.external.CheckAt(time.Time{})
		}
		a.maintainExternalReads()
		externalDrain(t, a, p, q)
		a.maintainExternalReads()
		externalDrain(t, a, p, q)
		if i == 1 && !reflect.DeepEqual(p.fileBody.Reading().Diff, expected) {
			t.Fatalf("worktree reading lost: old=%+v new=%+v", expected, p.fileBody.Reading().Diff)
		}
		if p.fileBody.Text() != body {
			t.Fatalf("worktree did not update: %q", p.fileBody.Raw())
		}
	}
	old := p.fileBody.Model()
	a.prefs.GitExecutable = "/missing/git"
	s.external = s.external.CheckAt(time.Time{})
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	if p.fileBody.Model() != old || s.external.Issue() == "" {
		t.Fatal("failed observation destroyed body or lacked error")
	}
	a.prefs.GitExecutable = ""
	look := func() {
		s.external = s.external.CheckAt(time.Time{})
		a.maintainExternalReads()
		externalDrain(t, a, p, q)
	}
	if look(); s.external.Issue() != "" || s.external.Failures() != 0 {
		t.Fatal("a page that is up to date kept the failures", s.external.Failures())
	}
	s.externalFailed(p.repo, errors.New("offline"))
	if err := os.WriteFile(path, []byte("third external edit\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if look(); !p.externalDirty || s.external.Failures() != 1 {
		t.Fatal("the failures were forgotten before the page was read", s.external.Failures())
	}
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	if p.externalDirty || s.external.Failures() != 0 || p.fileBody.Text() != "third external edit\n" {
		t.Fatal("reading the page did not settle the failures", s.external.Failures())
	}
	if err := os.WriteFile(path, []byte("fourth external edit\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if look(); !p.externalDirty {
		t.Fatal("the fourth edit was not noticed")
	}
	if err := os.WriteFile(filepath.Join(p.repo.Path, ".git", "index"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	if !p.externalDirty || s.external.Failures() != 1 || s.external.Issue() == "" || p.fileBody.Text() != "third external edit\n" {
		t.Fatal("a page that could not be read does not delay the next check", s.external.Failures(), s.external.Issue())
	}
}

func TestCommentRowsWaitWhileTheRepositoryCannotBeChecked(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	s := a.current()
	p.workingCommentLocations = (workingCommentLocations{}).Updated(a.workingCommentLocationKey(s, p), map[string]workingcommentread.Location{"one": {Status: "found"}}, 1, time.Time{})
	if a.workingCommentRow(s, p, "one").Status != "found" {
		t.Fatal("rows of the current state are not shown")
	}
	s.externalFailed(p.repo, errors.New("offline"))
	if a.workingCommentRow(s, p, "one").Status != "pending" {
		t.Fatal("rows are shown although the file may have changed")
	}
}

func TestExternalObservationDoesNotInvalidateStableUIToken(t *testing.T) {
	a, p, q := historyReadFixture(t)
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	before := a.UIState().Token
	a.current().external = a.current().external.CheckAt(time.Time{})
	a.maintainExternalReads()
	if got := a.UIState().Token; got != before {
		t.Fatal("poll admission invalidated token", before, got)
	}
	externalDrain(t, a, p, q)
	if got := a.UIState().Token; got != before {
		t.Fatal("no-op completion invalidated token", before, got)
	}
}
func TestExternalDefersPendingFileSelection(t *testing.T) {
	a, p, q := historyReadFixture(t)

	p.externalDirty = true
	r := a.ExecuteUICommand(a.pageCommandRequest("file.select", `{"path":"other.txt"}`))
	if r.Status != "accepted" {
		t.Fatal(r)
	}
	seq := p.primaryJob.Seq
	a.maintainExternalReads()
	if p.primaryJob.Seq != seq {
		t.Fatal("auto read started during command")
	}
	externalDrain(t, a, p, q)
	done, _ := a.UICommandResult(r.RequestID)
	if done.Status != "completed" || p.CurrentPath() != "other.txt" || !p.externalDirty {
		t.Fatal("automatic refresh overtook selection", done, p.CurrentPath())
	}
}
func TestExternalPresentationKeyStableForSelectionsAndDirectories(t *testing.T) {
	a, p, _ := historyReadFixture(t)
	p.timeline = p.timeline.Adding("one")
	p.timeline = p.timeline.Adding("two")
	p.files = p.files.Opening("src")
	p.files = p.files.Opening("docs")
	key := externalPageKey(a.current(), p)
	for i := 0; i < 100; i++ {
		if got := externalPageKey(a.current(), p); got != key {
			t.Fatal("unordered selection produced unstable fence")
		}
	}
}
func TestExternalHistoryKeepsFilteredExpansionAndActualWindowStart(t *testing.T) {
	a, p, q := historyReadFixture(t)

	{
		nextQuery := p.timeline.Query()
		nextQuery.Text = ""
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Kind = ""
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.timeline = p.timeline.WithStart(1)
	p.files = p.files.Opening("before-filter").WithOptions(p.files.Options().WithFilter("current")).Arranged(false, false)
	p.closeFolders()
	p.files = p.files.Opening("matching/current")
	p.externalDirty = true
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	if p.timeline.Start() != 0 || p.timeline.Query().Skip != 0 {
		t.Fatal("anchor shifted window but restored obsolete skip", p.timeline.Start(), p.timeline.Query().Skip)
	}
	if !p.files.Opened("matching/current") || p.files.Opened("before-filter") {
		t.Fatal("filtered live expansion was overwritten")
	}
}
func TestExternalObservationKeepsMultipleBranchScope(t *testing.T) {
	a, p, q := historyReadFixture(t)
	s := a.current()
	for _, branch := range []string{"include-one", "include-two"} {
		if out, e := exec.Command("git", "-C", p.repo.Path, "branch", branch, map[string]string{"include-one": p.timeline.ID(0), "include-two": p.timeline.ID(1)}[branch]).CombinedOutput(); e != nil {
			t.Fatal(e, string(out))
		}
	}
	s.current().timeline = s.current().timeline.WithIncluded(map[string]bool{"refs/heads/include-one": true, "refs/heads/include-two": true})
	s.current().timeline = s.current().timeline.WithHidden(map[string]bool{"refs/heads/not-included": true})
	{
		nextQuery := p.timeline.Query()
		nextQuery.Text = ""
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Kind = ""
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("scope draft"))
	beforeIncluded, beforeHidden := cmdkernel.Key(s.current().timeline.Included()), cmdkernel.Key(s.current().timeline.Hidden())
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	a.maintainExternalReads()
	externalDrain(t, a, p, q)
	if cmdkernel.Key(s.current().timeline.Included()) != beforeIncluded || cmdkernel.Key(s.current().timeline.Hidden()) != beforeHidden || p.timeline.Draft().Text() != "scope draft" || len(p.timeline.Query().Tips) != 2 {
		t.Fatal("observation changed branch range", p.timeline.Query().Tips)
	}
}
func TestHeadlessWorkspaceFrameDoesNotStartObserver(t *testing.T) {
	a, _, _ := historyReadFixture(t)
	a.beginWorkspaceFrame()
	if !reflect.DeepEqual(a.current().external, external.Repository{}) || a.current().externalJob.Seq != 0 {
		t.Fatal("headless frame started background Git observation")
	}
}
