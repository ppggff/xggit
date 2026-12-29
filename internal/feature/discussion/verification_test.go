package discussion

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestVerifyTiesPublicationToFrozenWorktreeAndConfirmation(t *testing.T) {
	c := lineContent()
	c.Anchor.Worktree = "work"
	a, err := c.Line("new", 8, 9)
	if err != nil {
		t.Fatal(err)
	}
	s := discussionData()
	v := Change{id: "thread.create", request: collaboration.Request{Anchor: a}, changed: true, before: s, next: collaboration.Clone(s), result: collaboration.Result{ID: "t"}}
	if target, ok := v.verifyPublish(); !ok || target != a {
		t.Fatal("verification skipped")
	}
	changed := c
	changed.Path = "other"
	if v.verifiedPublish(changed, true) || v.verified || v.next.Threads["t"].Anchor.ScopeOnly {
		t.Fatal("published for another file")
	}
	if v.verifiedPublish(Content{}, true) {
		t.Fatal("published without a patch")
	}
	if !v.verifiedPublish(c, true) || !v.next.Threads["t"].Anchor.ScopeOnly || s.Threads["t"].Anchor.ScopeOnly {
		t.Fatal("scope-only verification did not isolate candidate")
	}
	if _, ok := v.verifyPublish(); ok {
		t.Fatal("verified twice")
	}
	v.verified, v.recovered = false, true
	if _, ok := v.verifyPublish(); ok {
		t.Fatal("recovered draft started verification")
	}
	d := Change{id: "thread.delete", before: s, request: collaboration.Request{Target: "t", ExpectedRevision: 4}}
	if id, anchor, ok := d.verifyDelete(); !ok || id != "t" || anchor != s.Threads["t"].Anchor {
		t.Fatal("wrong delete anchor")
	}
	current := State{}.WithView(View{HistoryConfirm: "t", HistoryConfirmRevision: 4})
	if d.verifiedDelete(current, "legacy") || d.verifiedDelete(current, "current") || d.verifiedDelete(State{}, "history") || d.verifiedDelete(current.WithView(View{HistoryConfirm: "t", HistoryConfirmRevision: 5}), "history") {
		t.Fatal("invalidated confirmation accepted")
	}
	if !d.verifiedDelete(current, "history") {
		t.Fatal("lost confirmation")
	}
	if _, _, ok := d.verifyDelete(); ok {
		t.Fatal("duplicate removal verification")
	}
}
func TestVerifyHistoricalThreadRequiresPageRevisionAndNoPendingDraft(t *testing.T) {
	h := storeHost(t)
	s := discussionData()
	if err := h.access.Store.Commit(0, s); err != nil {
		t.Fatal(err)
	}
	r := collaboration.Request{Repository: "s", Page: "p", Target: "t", ExpectedRevision: 4, RequestID: "delete"}
	rejected(t, h, "thread.delete", r, "确认")
	h.page.Kind = pagekind.Working
	h.page.Notes = State{}.WithView(View{HistoryOpen: true, HistoryConfirm: "t", HistoryConfirmRevision: 3})
	rejected(t, h, "thread.delete", r, "更新")
	h.page.Notes = h.page.Notes.WithView(View{HistoryOpen: true, HistoryConfirm: "t", HistoryConfirmRevision: 4})
	rejected(t, h, "thread.delete", r, "失效")
	h.reading.Status = "history"
	h.access.Local = h.access.Local.WithPending(collaboration.Draft{ID: "p/reply:t", Kind: "reply:t", Target: "t", Page: "p", Space: "s"})
	rejected(t, h, "thread.delete", r, "未保存")
	h.access.Local = Local{}
	h.handoff = func(active bool) error { return os.ErrPermission }
	if _, err := Resolve(h, "thread.delete", r); err != os.ErrPermission {
		t.Fatal("handoff error ignored", err)
	}
	h.handoff = nil
	v := resolve(t, h, "thread.delete", r)
	if !v.changed || v.result.ID != "t" || h.access.Store.Snapshot().Threads["t"].ID == "" || v.next.Threads["t"].ID != "" {
		t.Fatal("deletion escaped preparation")
	}
}
func TestVerifyReferenceRechecksTargetAndRevision(t *testing.T) {
	s := discussionData()
	todo := s.Todos["one"]
	todo.Items = []collaboration.TodoItem{{ID: "entry", Kind: "todo", Target: "two"}, {ID: "foreign", Kind: "todo", Target: "foreign"}}
	s.Todos["one"] = todo
	if !ItemCurrent(s, "one", "entry", todo.Revision, false, "two", "") || ItemCurrent(s, "one", "foreign", todo.Revision, true, "", "") || ItemCurrent(s, "one", "entry", todo.Revision+1, false, "two", "") || ItemCurrent(s, "one", "entry", todo.Revision, false, "one", "") || ItemCurrent(s, "one", "none", todo.Revision, false, "two", "") {
		t.Fatal("navigation crossed revision or space")
	}
	if rows := References(s, todo); len(rows) != 2 || rows[0].Title != "beta" || rows[1].Status != "unavailable" {
		t.Fatal(rows)
	}
	if EditorLabel("comment.reply") == "" || EditorLabel("unknown") != "" {
		t.Fatal("unexpected editor label")
	}
}
func TestGitBranchReadRetainsPreparedEntriesAndReportsMissingCommit(t *testing.T) {
	dir := t.TempDir()
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "user.name=Tester", "-c", "user.email=discussion@example.test"}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatal(args, err, string(out))
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q", "-b", "main")
	git("commit", "--allow-empty", "-qm", "base")
	id := git("rev-parse", "HEAD")
	repo, err := gitread.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	s := collaboration.NewState()
	for _, key := range []string{"one", "two", "missing", "empty"} {
		oid := id
		if key == "missing" {
			oid = strings.Repeat("0", 40)
		}
		if key == "empty" {
			oid = ""
		}
		s.Threads[key] = collaboration.Thread{ID: key, Space: "s", Anchor: collaboration.Anchor{Kind: "commit", OID: oid}, Root: "c" + key}
		s.Comments["c"+key] = collaboration.Comment{ID: "c" + key, Thread: key, Body: "message"}
	}
	p := &Projection{space: "s", state: s}
	key := p.IndexKey()
	read := p.BranchRead()
	if key == "" || !p.HasEntries() {
		t.Fatal("index not prepared")
	}
	p.entries = nil
	p.state = collaboration.NewState()
	index := read.Read(t.Context(), repo, key, "refs/heads/main")
	if index.Key() != key || !index.Ready() || !index.Matches(id) || index.Matches("") || index.Issue() == "" {
		t.Fatal("lost valid matches on partial failure")
	}
	if read.Read(t.Context(), repo, key, "refs/heads/other").Matches(id) {
		t.Fatal("wrong branch")
	}
}

func TestVerificationRejectsStaleResultsAndKeepsRetryCodes(t *testing.T) {
	s := discussionData()
	c := lineContent()
	c.Anchor.Worktree = "work"
	a, err := c.Line("new", 8, 9)
	if err != nil {
		t.Fatal(err)
	}
	v := Change{id: "thread.create", request: collaboration.Request{Anchor: a}}
	publish, ok := v.Verification()
	if !ok || publish.Task() != "verify-comment-location" || publish.FailureCode() != "comment_publish_failed" {
		t.Fatal(publish)
	}
	if failed := v.Accept(Evidence{check: publish}, true, State{}, func() Content { return Content{} }); failed == nil || failed.Code != "stale_comment_anchor" {
		t.Fatal(failed)
	}
	if failed := v.Accept(Evidence{check: publish}, true, State{}, func() Content { return c }); failed != nil {
		t.Fatal(failed)
	}
	if _, ok := v.Verification(); ok {
		t.Fatal("duplicate request")
	}
	d := Change{id: "thread.delete", before: s, request: collaboration.Request{Target: "t", ExpectedRevision: 4}}
	check, ok := d.Verification()
	if !ok || check.Task() != "verify-historical-comment" || check.FailureCode() != "comment_delete_failed" {
		t.Fatal(check)
	}
	notes := State{}.WithView(View{HistoryConfirm: "t", HistoryConfirmRevision: 4})
	response := Evidence{check: check, status: "history"}
	if err := d.Accept(response, false, notes, nil); err == nil || err.Code != "comment_location_changed" {
		t.Fatal(err)
	}
	if err := d.Accept(Evidence{check: publish}, true, notes, nil); err == nil || err.Code != "stale_comment_anchor" {
		t.Fatal(err)
	}
	if err := d.Accept(response, true, notes, nil); err != nil {
		t.Fatal(err)
	}
	if err := d.Accept(response, true, notes, nil); err == nil {
		t.Fatal("duplicate")
	}
	if _, _, ok := d.PendingDraft(Local{}, d.Target()); ok {
		t.Fatal("delete retained as draft")
	}
	draft := Change{id: "collaboration.draft", next: s, request: collaboration.Request{DraftID: "p/new"}}
	s.Drafts["p/new"] = collaboration.Draft{ID: "p/new", Body: "pending"}
	local, effect, ok := draft.PendingDraft(Local{}, draft.Target())
	if pending, found := local.Pending("p/new"); !ok || !found || pending.Body != "pending" || effect.Kind != "collaboration.draft.unsaved" || effect.Before.Path != effect.After.Path {
		t.Fatal(effect, pending)
	}
}
