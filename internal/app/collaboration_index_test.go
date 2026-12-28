package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/feature/discussion"

	"github.com/egoist/mygo/ui"
)

func TestCollaborationTypedAnchorsIndexAndLocation(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	original := capturePage(p)
	anchor := collaborationAnchor(p)
	key := anchorEditor(anchor)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: key})
	r, cmd, err := discussion.DraftRequest(a.collaboration.snapshot(), a.collaborationSpace(a.current()), p.ID(), key)
	if err != nil {
		t.Fatal(err)
	}
	r.Body = "统一索引中的提交评论"
	collabRun(t, a, p, "collaboration.draft", r)
	v := wait(collabRun(t, a, p, cmd, r))
	if v.Status != "completed" {
		t.Fatal(v.Error)
	}
	var result collaboration.Result
	b, _ := json.Marshal(v.Data)
	json.Unmarshal(b, &result)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	q := a.current().current()
	m := a.collaborationModel(a.current(), q, false, nil)
	if len(m.Entries) != 1 || m.Entries[0].Kind != "comment" {
		t.Fatal(m.Entries)
	}
	collabRun(t, a, q, "collaboration.view", collaboration.Request{Kind: "tag", Target: "todo"})
	if len(a.collaborationModel(a.current(), q, false, nil).Entries) != 0 {
		t.Fatal("ordinary Todo filter includes comment")
	}
	collabRun(t, a, q, "collaboration.view", collaboration.Request{Kind: "tag", Target: "comment"})
	readRun(t, a, wait, "comment.locate", actionExample{Target: "thread:" + result.ID})
	dest := a.current().current()
	if dest != p || !dest.notes.Open() || dest.CommitID() != anchor.OID {
		t.Fatal("source navigation failed")
	}
	if p.timeline.Draft().Text() != original.SearchText || p.CurrentPath() != original.CurrentPath {
		t.Fatal("source page changed")
	}
}

func TestCollaborationWorkingLocationAndStalePublish(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	if err := os.WriteFile(filepath.Join(p.repo.Path, "other.txt"), []byte("working comment\n"), 0600); err != nil {
		t.Fatal(err)
	}
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	w := a.current().current()
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	if a.current().current() != w || a.current().pages.Len() != 2 {
		t.Fatal("repeated workspace.open created another tab")
	}
	v := wait(collabRun(t, a, w, "collaboration.view", collaboration.Request{Kind: "toggle"}))
	if v.Status != "completed" {
		t.Fatal(v.Error)
	}
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	anchor, lineErr := collaborationLineAnchor(w, "new", 1, 1)
	if lineErr != nil || anchor.Snapshot != "" || anchor.Patch != "" || anchor.Worktree != w.repo.Location() {
		t.Fatal("expected location-only anchor", anchor, lineErr)
	}
	key := anchorEditor(anchor)
	if len(key) > 2000 {
		t.Fatal("patch leaked into key")
	}
	collabRun(t, a, w, "collaboration.view", collaboration.Request{Kind: "edit", Target: key})
	r, cmd, err := discussion.DraftRequest(a.collaboration.snapshot(), a.collaborationSpace(a.current()), w.ID(), key)
	if err != nil {
		t.Fatal(err)
	}
	r.Body = "working line comment"
	collabRun(t, a, w, "collaboration.draft", r)
	v = wait(collabRun(t, a, w, cmd, r))
	if v.Status != "completed" {
		t.Fatal("publish", v.Error)
	}
	var result collaboration.Result
	b, _ := json.Marshal(v.Data)
	json.Unmarshal(b, &result)
	readRun(t, a, wait, "comment.locate", actionExample{Target: "thread:" + result.ID})
	dest := a.current().current()
	if dest != w || !dest.notes.Expanded(key) || dest.CurrentPath() != "other.txt" {
		t.Fatal("expected live worktree location", dest.Kind(), dest.CurrentPath())
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: w.ID()})
	collabRun(t, a, w, "collaboration.view", collaboration.Request{Kind: "edit", Target: key})
	r, cmd, _ = discussion.DraftRequest(a.collaboration.snapshot(), a.collaborationSpace(a.current()), w.ID(), key)
	r.Body = "draft retained"
	collabRun(t, a, w, "collaboration.draft", r)
	os.WriteFile(filepath.Join(w.repo.Path, "other.txt"), []byte("changed after draft\n"), 0600)
	v = wait(collabRun(t, a, w, cmd, r))
	if v.Status == "completed" {
		t.Fatal("stale location published")
	}
	if a.collaboration.snapshot().Drafts[r.DraftID].Body != r.Body {
		t.Fatal("lost stale draft")
	}
	readRun(t, a, wait, "comment.locate", actionExample{Target: "thread:" + result.ID})
	page := a.current().current()
	if page.Kind() != "working" || !page.notes.HistoryOpen() || page.notes.HistoryThread() != result.ID {
		t.Fatal("missing history destination")
	}
	for range 2 {
		v = wait(collabRun(t, a, page, "collaboration.view", collaboration.Request{Kind: "history-toggle"}))
		if v.Status != "completed" {
			t.Fatal(v.Error)
		}
	}
	history := a.workingCommentsUIState(a.current(), page, true)
	if history.History != 1 || history.Locations[result.ID].Status != "history" {
		t.Fatalf("incorrect history state: %#v", history)
	}
	deleteRequest := collaboration.Request{Target: result.ID, ExpectedRevision: result.Revision, Repository: a.repositoryCommandKey(a.current()), Page: page.ID()}
	if got := a.submitCollaboration("thread.delete", deleteRequest); got.Status != "rejected" {
		t.Fatal("deleted without confirmation", got.Status)
	}
	collabRun(t, a, page, "collaboration.view", collaboration.Request{Kind: "history-confirm", Target: result.ID})
	if got := a.submitCollaboration("thread.delete", deleteRequest); got.Status != "rejected" {
		t.Fatal("deleted with a matching draft", got.Status)
	}
	collabRun(t, a, w, "collaboration.draft.discard", collaboration.Request{DraftID: r.DraftID})
	if err = os.WriteFile(filepath.Join(w.repo.Path, "other.txt"), []byte("working comment\n"), 0600); err != nil {
		t.Fatal(err)
	}
	v = wait(a.submitCollaboration("thread.delete", deleteRequest))
	if v.Status == "completed" || a.collaboration.snapshot().Threads[result.ID].ID == "" {
		t.Fatal("deleted a comment whose location returned", v.Status)
	}
	if err = os.WriteFile(filepath.Join(w.repo.Path, "other.txt"), []byte("changed after draft\n"), 0600); err != nil {
		t.Fatal(err)
	}
	v = wait(a.submitCollaboration("thread.delete", deleteRequest))
	if v.Status != "completed" || a.collaboration.snapshot().Threads[result.ID].ID != "" {
		t.Fatal("confirmed historical deletion failed", v.Status, v.Error)
	}
}

func TestCollaborationWorkingEmptyScopeAndOverview(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	path := filepath.Join(p.repo.Path, "other.txt")
	if err := os.WriteFile(path, []byte("working overview line\n"), 0600); err != nil {
		t.Fatal(err)
	}
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	s, w := a.current(), a.current().current()
	publish := func(anchor collaboration.Anchor, body string) string {
		t.Helper()
		key := anchorEditor(anchor)
		collabRun(t, a, w, "collaboration.view", collaboration.Request{Kind: "edit", Target: key})
		draft, cmd, err := discussion.DraftRequest(a.collaboration.snapshot(), a.collaborationSpace(s), w.ID(), key)
		if err != nil {
			t.Fatal(err)
		}
		draft.Body = body
		collabRun(t, a, w, "collaboration.draft", draft)
		v := wait(collabRun(t, a, w, cmd, draft))
		var result collaboration.Result
		b, _ := json.Marshal(v.Data)
		if err := json.Unmarshal(b, &result); v.Status != "completed" || err != nil || result.ID == "" {
			t.Fatal("publish", v.Status, v.Error, err)
		}
		return result.ID
	}
	readRun(t, a, wait, "comparison.configure", compareExample{Scope: "staged"})
	empty := publish(collaborationAnchor(w), "Review even with an empty index")
	readRun(t, a, wait, "comparison.configure", compareExample{Scope: "unstaged"})
	changed := publish(collaborationAnchor(w), "Unstaged file review")
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	anchor, err := collaborationLineAnchor(w, "new", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	line := publish(anchor, "Review on the changed line")
	readRun(t, a, wait, "comparison.configure", compareExample{Scope: "all"})
	all := publish(collaborationAnchor(w), "Review across the workspace")
	toggleHistory := func() {
		t.Helper()
		if v := wait(collabRun(t, a, w, "collaboration.view", collaboration.Request{Kind: "history-toggle"})); v.Status != "completed" {
			t.Fatal(v.Status, v.Error)
		}
	}
	toggleHistory()
	m := a.collaborationModel(s, w, true, nil)
	status := a.workingCommentsUIState(s, w, true)
	if !status.Overview || m.WorkingLocationRevision == 0 || len(m.Threads) != 4 || len(m.Comments) != 4 || m.HistoryCount != 0 ||
		status.Locations[empty].Status != "current" || status.Locations[empty].Scope != "staged" ||
		m.WorkingOrigins[empty] != "已暂存" || m.WorkingOrigins[changed] != "未暂存" ||
		!strings.Contains(m.WorkingOrigins[line], "other.txt L1") || m.WorkingOrigins[all] != "" {
		t.Fatalf("incorrect overview: %+v; locations: %+v", m, status)
	}
	readRun(t, a, wait, "comment.locate", actionExample{Target: "thread:" + empty})
	dest := s.current()
	m = a.collaborationModel(s, dest, true, nil)
	if dest.Scope() != "staged" || dest.notes.HistoryOpen() || len(m.Threads) != 1 || m.Threads[0].ID != empty || len(m.WorkingOrigins) != 0 {
		t.Fatalf("empty scope lost its comment after locating: %s %+v", dest.Scope(), m)
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: w.ID()})
	if err := os.WriteFile(path, []byte("new\n"), 0600); err != nil {
		t.Fatal(err)
	}
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	toggleHistory()
	toggleHistory()
	m = a.collaborationModel(s, w, true, nil)
	if len(m.Threads) != 1 || m.Threads[0].ID != empty || m.HistoryCount != 3 || len(m.History) != 3 {
		t.Fatalf("cleared changes and empty-scope discussion should have separate lifecycles: %+v", m)
	}
	clean := publish(collaborationAnchor(w), "Review with an entirely clean worktree")
	toggleHistory()
	if got := a.workingCommentsUIState(s, w, true).Locations[clean].Status; got != "current" {
		t.Fatal("clean overall comment was not current", got)
	}
	commit := exec.Command("git", "-C", p.repo.Path, "-c", "user.name=QA", "-c", "user.email=qa@example.invalid", "commit", "--allow-empty", "-m", "Advance the baseline")
	if b, err := commit.CombinedOutput(); err != nil {
		t.Fatalf("advance Git baseline: %v %s", err, b)
	}
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	toggleHistory()
	if state := a.workingCommentsUIState(s, w, true); state.Locations[empty].Status != "history" || state.Locations[clean].Status != "history" {
		t.Fatalf("empty-scope comments should keep their original Git baseline: %+v", state)
	}
	a.collaboration.store.Close()
	store, err := collaboration.Open(filepath.Dir(prefPath()))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	saved := store.Snapshot()
	if !saved.Threads[empty].Anchor.ScopeOnly || !saved.Threads[clean].Anchor.ScopeOnly || saved.Threads[changed].Anchor.ScopeOnly || saved.Threads[line].Anchor.ScopeOnly || len(saved.Drafts) != 0 {
		t.Fatal("scope marker or draft completion did not survive reopening")
	}
}

func TestCollaborationWorkingRenameAndLinkedWorktreeIsolation(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	git := func(path string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", path, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false"}, args...)...)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fixture %v: %v: %s", args, err, output)
		}
	}
	write := func(path, text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var base strings.Builder
	for i := range 40 {
		fmt.Fprintf(&base, "Line %02d with stable original content\n", i+1)
	}
	fileA := filepath.Join(p.repo.Path, "other.txt")
	write(fileA, base.String())
	git(p.repo.Path, "commit", "-am", "Rename fixture")
	linked := filepath.Join(t.TempDir(), "linked")
	git(p.repo.Path, "worktree", "add", "--detach", linked, "HEAD")
	linked, err := filepath.EvalSymlinks(linked)
	if err != nil {
		t.Fatal(err)
	}
	const original = "Line 12 with stable original content"
	const body = "Different line used for the staged comment"
	changed := strings.Replace(base.String(), original, body, 1)
	for _, path := range []string{p.repo.Path, linked} {
		write(filepath.Join(path, "other.txt"), changed)
		git(path, "add", "--", "other.txt")
	}
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	s := a.current()
	s.worktrees, err = s.repo.Worktrees(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	w := s.current()
	readRun(t, a, wait, "comparison.configure", compareExample{Scope: "staged"})
	anchor, err := collaborationLineAnchor(w, "new", 12, 12)
	if err != nil {
		t.Fatal(err)
	}
	key := anchorEditor(anchor)
	collabRun(t, a, w, "collaboration.view", collaboration.Request{Kind: "edit", Target: key})
	draft, id, err := discussion.DraftRequest(a.collaboration.snapshot(), a.collaborationSpace(s), w.ID(), key)
	if err != nil {
		t.Fatal(err)
	}
	draft.Body = "Comment on worktree A"
	collabRun(t, a, w, "collaboration.draft", draft)
	published := wait(collabRun(t, a, w, id, draft))
	var result collaboration.Result
	value, _ := json.Marshal(published.Data)
	if err = json.Unmarshal(value, &result); err != nil || published.Status != "completed" || result.ID == "" {
		t.Fatal("publish", published.Status, published.Error, err)
	}
	collabRun(t, a, w, "collaboration.view", collaboration.Request{Kind: "edit", Target: key})
	draft, _, err = discussion.DraftRequest(a.collaboration.snapshot(), a.collaborationSpace(s), w.ID(), key)
	if err != nil {
		t.Fatal(err)
	}
	draft.Body = "Keep original worktree draft"
	collabRun(t, a, w, "collaboration.draft", draft)

	git(p.repo.Path, "mv", "--", "other.txt", "renamed.txt")
	write(filepath.Join(p.repo.Path, "renamed.txt"), "New first line\n"+changed)
	git(p.repo.Path, "add", "--", "renamed.txt")
	readRun(t, a, wait, "worktree.activate", tabExample{Path: linked, Repository: s.repo.Identity(), Page: w.ID()})
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	b := s.current()
	readRun(t, a, wait, "comparison.configure", compareExample{Scope: "staged"})
	wait(collabRun(t, a, b, "collaboration.view", collaboration.Request{Kind: "toggle"}))
	if history := a.workingCommentsUIState(s, b, true); b.repo.Path != linked || history == nil || len(history.Locations) != 0 {
		t.Fatal("similar staged content in B inherited A's comment", b.repo.Path, history)
	}
	readRun(t, a, wait, "comment.locate", actionExample{Target: "thread:" + result.ID})
	dest := s.current()
	if dest.repo.Location() != anchor.Worktree || dest.CurrentPath() != "renamed.txt" || dest.notes.HistoryOpen() {
		t.Fatal("location did not open the renamed file in worktree A", dest.repo.Location(), dest.CurrentPath())
	}
	located := wait(collabRun(t, a, dest, "collaboration.view", collaboration.Request{Kind: "history-toggle"}))
	if located.Status != "completed" {
		t.Fatal(located.Error)
	}
	row := a.workingCommentsUIState(s, dest, true).Locations[result.ID]
	if row.Status != "current" || row.Path != "renamed.txt" || row.Line != 13 {
		t.Fatal("renamed file found the wrong line", row)
	}
	if a.collaboration.snapshot().Drafts[draft.DraftID].Body != draft.Body || b.CurrentPath() != "other.txt" {
		t.Fatal("location changed the original draft or the source worktree page")
	}
}

func TestCollaborationLineCreationAndBranchFilter(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	anchor, err := collaborationLineAnchor(p, "new", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	v := wait(collabRun(t, a, p, "thread.create", collaboration.Request{Kind: "line", Anchor: anchor, Body: "line root"}))
	if v.Status != "completed" {
		t.Fatal(v.Error)
	}
	var result collaboration.Result
	b, _ := json.Marshal(v.Data)
	json.Unmarshal(b, &result)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	q := a.current().current()
	refs, err := p.repo.Refs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	a.current().refs = refs
	var branch string
	for _, ref := range refs {
		if strings.HasPrefix(ref.Name, "refs/heads/") {
			branch = ref.Name
			break
		}
	}
	v = wait(collabRun(t, a, q, "collaboration.view", collaboration.Request{Kind: "branch", Target: branch}))
	if v.Status != "completed" {
		t.Fatal(v.Error)
	}
	if len(a.collaborationModel(a.current(), q, false, nil).Entries) != 1 {
		t.Fatal("branch index not installed", q.collaborationIndex)
	}
	readRun(t, a, wait, "comment.locate", actionExample{Target: "thread:" + result.ID})
	dest := a.current().current()
	if dest != p || !dest.notes.Expanded(anchorEditor(anchor)) || dest.CurrentPath() != "other.txt" || !dest.hasDiff() {
		t.Fatal("line source not restored", dest.CurrentPath())
	}
	if len(dest.fileBodyReadingValue().Diff.Sides[1].Selections) == 0 {
		t.Fatal("missing line selection")
	}
}

func TestCollaborationInlineEditorActuallyMounted(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	anchor, err := collaborationLineAnchor(p, "new", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: anchorEditor(anchor)})
	var count int
	tt := ui.NewTester(func(c *ui.Context) {
		f, e := a.projectFileBodyText(c, a.current(), p)
		if e != nil {
			t.Fatal(e)
		}
		count = len(f.model.Reviews())
		a.fileView(c, a.current(), p)
	}, 900, 700)
	tt.Frame()
	tt.Frame()
	if count != 1 {
		t.Fatal("missing review projection", count)
	}
	if _, ok := tt.Find("讨论草稿"); !ok {
		t.Fatal("inline composer not rendered", a.error)
	}
}

func TestCollaborationLateInlineEditorActuallyMounted(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	git := func(args ...string) {
		t.Helper()
		c := exec.Command("git", append([]string{"-C", p.repo.Path, "-c", "commit.gpgsign=false"}, args...)...)
		if b, e := c.CombinedOutput(); e != nil {
			t.Fatal(e, string(b))
		}
	}
	text := strings.Repeat("unchanged\n", 23)
	os.WriteFile(filepath.Join(p.repo.Path, "other.txt"), []byte(text+"old\nend\n"), 0600)
	git("commit", "-am", "late base")
	os.WriteFile(filepath.Join(p.repo.Path, "other.txt"), []byte(text+"new\nend\n"), 0600)
	git("commit", "-am", "late changed")
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text("late changed"), Kind: "message"})
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	anchor, err := collaborationLineAnchor(p, "new", 24, 24)
	if err != nil {
		t.Fatal(err)
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: anchorEditor(anchor)})
	tt := ui.NewTester(func(c *ui.Context) { a.fileView(c, a.current(), p) }, 900, 700)
	tt.Frame()
	tt.Frame()
	if _, ok := tt.Find("讨论草稿"); !ok {
		t.Fatal("late inline composer not rendered", a.error)
	}
}

func TestCollaborationComparisonAnchorRoundTrip(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "history.search", historyMenuInput{Query: cmdexec.Text(""), Kind: "message"})
	old, next := p.timeline.ID(1), p.timeline.ID(0)
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{old, next}})
	q := a.current().current()
	anchor := collaborationAnchor(q)
	if anchor.Kind != "comparison" {
		t.Fatal(anchor)
	}
	v := wait(collabRun(t, a, q, "thread.create", collaboration.Request{Kind: "comparison", Anchor: anchor, Body: "comparison root"}))
	if v.Status != "completed" {
		t.Fatal(v.Error)
	}
	var result collaboration.Result
	b, _ := json.Marshal(v.Data)
	json.Unmarshal(b, &result)
	readRun(t, a, wait, "comment.locate", actionExample{Target: "thread:" + result.ID})
	dest := a.current().current()
	if dest != q || dest.Comparison().Old != old || dest.Comparison().New != next {
		t.Fatal(dest.Comparison())
	}
	if !dest.notes.Open() {
		t.Fatal("comparison discussion not opened")
	}
}
