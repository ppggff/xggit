package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/feature/discussion"
	"xggit/internal/workspacenav"
)

func TestCollaborationLegacySnapshotDraftRecoveryPreservesBody(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	content := strings.Repeat("saved snapshot line\n", 18000)
	if err := os.WriteFile(filepath.Join(p.repo.Path, "other.txt"), []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	w := a.current().current()
	if v := wait(collabRun(t, a, w, "collaboration.view", collaboration.Request{Kind: "toggle"})); v.Status != "completed" {
		t.Fatal(v.Error)
	}
	anchor := collaborationAnchor(w)
	patch, err := w.repo.PatchContext(t.Context(), w.Comparison(), w.files.Files()[0], true)
	if err != nil {
		t.Fatal(err)
	}
	anchor.Patch, anchor.Snapshot = string(patch), collaboration.Hash(string(patch))
	anchor.Worktree = ""
	if len(anchor.Patch) < 256*1024 {
		t.Fatal("fixture does not cover command payload limit")
	}
	state := a.collaboration.store.Snapshot()
	key := anchorEditor(anchor)
	r := collaboration.Draft{ID: w.ID() + "/" + key, Page: w.ID(), Kind: key, Space: a.collaborationSpace(a.current()), Anchor: anchor, Body: "preserved frozen draft"}
	state.Drafts[r.ID] = r
	if err := a.collaboration.store.Commit(state.Revision, state); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.repo.Path, "other.txt"), []byte("new working content\n"), 0600); err != nil {
		t.Fatal(err)
	}
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	q := a.current().current()
	// The original page may be closed; recovery must depend only on persisted identity.
	s := a.current()
	for i, v := range s.pages.All() {
		if v == w {
			s.pages.CloseAt(i, workspacenav.SelectNext)
			break
		}
	}
	for i, v := range s.pages.All() {
		if v == q {
			s.pages.SelectAt(i)
		}
	}
	collabRun(t, a, q, "collaboration.view", collaboration.Request{Kind: "resume", Target: r.ID})
	m := a.collaborationModel(s, q, false, nil)
	if !m.Recovered || !strings.Contains(m.RecoveryLabel, "重新核对") || m.Draft.Body != r.Body || m.Draft.Anchor.Patch != "" || !m.LocationUnavailable {
		t.Fatal("recovery not explicit", m.RecoveryLabel)
	}
	state = a.collaboration.snapshot()
	if got := state.Drafts[m.Draft.DraftID]; got.Body != r.Body || got.Anchor.Patch != anchor.Patch || len(state.Threads) != 0 {
		t.Fatal("legacy draft changed")
	}
}

func TestCollaborationRejectsForgedAnchorDraft(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	anchor := collaborationAnchor(p)
	anchor.OID = strings.Repeat("f", 40)
	r := collaboration.Request{Repository: a.repositoryCommandKey(a.current()), Page: p.ID(), Kind: "edit", Target: anchorEditor(anchor)}
	before := a.collaboration.snapshot().Revision
	v := a.submitCollaboration("collaboration.view", r)
	if v.Status != "rejected" || a.collaboration.snapshot().Revision != before {
		t.Fatal("unverified target persisted", v.Status, v.Error)
	}
}

func TestCollaborationNilStoreLocationDoesNotPanic(t *testing.T) {
	a, p, _ := readingFixture(t)
	if _, err := a.prepareCommentLocation(a.current(), p, "thread:missing"); err == nil {
		t.Fatal("missing store accepted")
	}
}

func TestCollaborationTypedCommitRecoveryAndSourceEditor(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	anchor := collaborationAnchor(p)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: anchorEditor(anchor)})
	m := a.collaborationModel(a.current(), p, true, nil)
	r := m.Draft
	r.Body = "typed commit draft"
	collabRun(t, a, p, "collaboration.draft", r)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	q := a.current().current()
	collabRun(t, a, q, "collaboration.view", collaboration.Request{Kind: "resume", Target: r.DraftID})
	if p.notes.Editing() != "" {
		t.Fatal("source still shows moved draft editor")
	}
	m = a.collaborationModel(a.current(), q, false, nil)
	if !m.Recovered || m.Draft.Body != r.Body {
		t.Fatal("lost typed commit draft")
	}
	v := wait(collabRun(t, a, q, m.Publish, m.Draft))
	if v.Status != "completed" {
		t.Fatal(v.Error)
	}
	for _, th := range a.collaboration.snapshot().Threads {
		if th.Anchor.OID != anchor.OID {
			t.Fatal("retargeted")
		}
	}
}

func TestCollaborationDirectDraftRejectsUnverifiedAnchor(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	anchor := collaborationAnchor(p)
	anchor.OID = strings.Repeat("f", 40)
	key := anchorEditor(anchor)
	r, _, _ := discussion.DraftRequest(a.collaboration.snapshot(), a.collaborationSpace(a.current()), p.ID(), key)
	r.Repository = a.repositoryCommandKey(a.current())
	r.Body = "forged"
	v := a.submitCollaboration("collaboration.draft", r)
	if v.Status != "rejected" || len(a.collaboration.snapshot().Drafts) != 0 {
		t.Fatal("unverified draft admitted", v.Status)
	}
}

func TestCollaborationIncompleteCachesRetrySameKey(t *testing.T) {
	a, _, wait := collaborationFixture(t)
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	q := a.current().current()
	{
		v := q.collaborationValue()
		v.Branch = "refs/heads/main"
		q.installCollaborationView(v)
	}
	q.collaborationIndex = discussion.PendingIndex(a.collaborationIndexKeyForProjection(a.current(), q, nil))
	seq := q.sourceJob.Seq
	a.maintainCollaborationIndex(a.current(), q)
	if q.sourceJob.Seq <= seq {
		t.Fatal("cancelled branch index never retried")
	}
	q.sourceJob.Stop()
}

func TestCollaborationResumeLineOpensOnlyItsPanel(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
	anchor, err := discussionContent(p).Line("new", 1, 1)
	if err != nil {
		t.Fatal(err)
	}
	key := anchorEditor(anchor)
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: key})
	m := a.collaborationModel(a.current(), p, true, &anchor)
	r := m.Draft
	r.Body = "line draft"
	collabRun(t, a, p, "collaboration.draft", r)
	{
		v := p.collaborationValue()
		v.Open = false
		p.installCollaborationView(v)
	}
	{
		v := p.collaborationValue()
		v.Expanded[key] = false
		p.installCollaborationView(v)
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "resume", Target: r.DraftID})
	if p.notes.Open() || !p.notes.Expanded(key) {
		t.Fatal("resume opens wrong comment panel")
	}
}

func TestCollaborationLegacyNewDraftRequiresVerifiedCommit(t *testing.T) {
	a, p, _ := collaborationFixture(t)
	key := "thread:commit:" + strings.Repeat("f", 40)
	r := collaboration.Request{Repository: a.repositoryCommandKey(a.current()), Page: p.ID(), Kind: "edit", Target: key}
	if v := a.submitCollaboration("collaboration.view", r); v.Status != "rejected" {
		t.Fatal("legacy edit accepted unverified commit", v.Status)
	}
	r, _, _ = discussion.DraftRequest(a.collaboration.snapshot(), a.collaborationSpace(a.current()), p.ID(), key)
	r.Repository = a.repositoryCommandKey(a.current())
	r.Body = "forged legacy"
	if v := a.submitCollaboration("collaboration.draft", r); v.Status != "rejected" {
		t.Fatal("legacy draft accepted unverified commit", v.Status)
	}
}

func TestCollaborationRecoveredEditShowsCurrentBodyAndKeepsBaseline(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	collabRun(t, a, p, "thread.create", collaboration.Request{Kind: "commit", OID: p.CommitID(), Body: "original body"})
	state := a.collaboration.snapshot()
	id := ""
	for key := range state.Comments {
		id = key
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "comment:" + id})
	r, _, _ := discussion.DraftRequest(a.collaboration.snapshot(), a.collaborationSpace(a.current()), p.ID(), p.notes.Editing())
	r.Body = "my preserved edit"
	collabRun(t, a, p, "collaboration.draft", r)
	collabRun(t, a, p, "comment.edit", collaboration.Request{Target: id, ExpectedRevision: state.Comments[id].Revision, Body: "newer body"})
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	q := a.current().current()
	collabRun(t, a, q, "collaboration.view", collaboration.Request{Kind: "resume", Target: r.DraftID})
	m := a.collaborationModel(a.current(), q, false, nil)
	if !m.Recovered || !m.Conflict || m.RecoveryCurrent != "newer body" || m.Draft.Body != r.Body || m.Draft.ExpectedRevision != r.ExpectedRevision {
		t.Fatal("recovery hid conflict or rebased draft", m.RecoveryCurrent)
	}
	changed := m.Draft
	changed.ExpectedRevision++
	changed.Repository = a.repositoryCommandKey(a.current())
	if v := a.submitCollaboration("collaboration.draft", changed); v.Status != "rejected" {
		t.Fatal("ordinary save changed conflict baseline", v.Status)
	}
}
