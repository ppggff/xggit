package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"

	"github.com/egoist/mygo/ui"
)

func TestCollaborationMigratesDuringWindowedReplyAndRestores(t *testing.T) {
	a, p, wait := collaborationFixture(t)
	s := a.current()
	space := a.collaborationSpace(s)
	dir := filepath.Dir(prefPath())
	path := filepath.Join(dir, collaboration.StorageFile)
	const originalDraft = "saved before migration"
	const root = "c000"
	const thread = "thread"
	draftID := p.ID() + "/reply-to:" + root
	anchor := collaboration.Anchor{Kind: "commit", OID: p.CommitID()}

	legacy := collaboration.NewState()
	legacy.Revision = 10
	for i := range 240 {
		id, parent := fmt.Sprintf("c%03d", i), root
		if i == 0 {
			parent = ""
		}
		legacy.Comments[id] = collaboration.Comment{
			ID: id, Thread: thread, Parent: parent, Body: "Comment " + id,
			Actor: collaboration.Actor{ID: "fixture", Name: "Fixture", Kind: "user"}, Revision: 1, Created: int64(i + 1),
		}
	}
	legacy.Threads[thread] = collaboration.Thread{ID: thread, Space: space, Root: root, Anchor: anchor, Revision: 1}
	legacy.Todos["original"] = collaboration.Todo{ID: "original", Space: space, Title: "Original Todo", Status: "open", Revision: 1}
	legacy.Grants["client"] = collaboration.Grant{
		ID: "client", Name: "QA client", Hash: collaboration.Hash("fixture-key"), ScopeMode: "selected", Scope: space,
	}
	legacy.Drafts[draftID] = collaboration.Draft{
		ID: draftID, Space: space, Page: p.ID(), Target: thread, Kind: "reply-to:" + root, Parent: root,
		Body: originalDraft, BaseRevision: 1,
	}
	raw, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	a.collaboration.store.Close()
	if err = os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	a.collaboration.store = nil
	a.loadCollaboration()
	if a.collaboration.store == nil {
		t.Fatal(a.collaboration.err)
	}
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "toggle"})
	collabRun(t, a, p, "collaboration.view", collaboration.Request{Kind: "edit", Target: "reply-to:" + root})
	tt := ui.NewTester(a.view, 1300, 940)
	tt.Frame()
	box, ok := tt.Find("评论列表")
	if !ok || !tt.HasText("讨论草稿") {
		t.Fatal("expected the visible-range list with a reply editor")
	}
	if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, raw) {
		t.Fatal("viewing the draft unexpectedly migrated the store", err)
	}
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Command("selectAll")
	tt.Type("after migration")
	tt.Scroll(box.X+box.W/2, box.Y+box.H/2, 0, 2400)
	tt.Frame()
	reading := a.collaborationModel(s, p, true, nil).DiscussionReading
	if reading.Ordinal < 20 {
		t.Fatal("the reply never moved out of the visible range", reading)
	}
	tt.Type(" and still typing")
	tt.Frame()
	if got := a.collaboration.store.Snapshot().Drafts[draftID].Body; got != "after migration and still typing" {
		t.Fatal("offscreen reply was not saved", got)
	}

	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	tt.Frame()
	if got := a.collaborationModel(s, p, true, nil).DiscussionReading; got != reading {
		t.Fatal("switching pages changed the comment anchor", reading, got)
	}
	want := a.collaboration.store.Snapshot()
	if len(want.Comments) != 240 || !reflect.DeepEqual(want.Grants, legacy.Grants) ||
		!reflect.DeepEqual(want.Todos, legacy.Todos) || !reflect.DeepEqual(want.Threads, legacy.Threads) {
		t.Fatal("editing a draft changed original content or authorization")
	}
	if _, _, err := a.collaboration.store.Authenticate(space, "fixture-key"); err != nil {
		t.Fatal("original authorization no longer works", err)
	}
	if _, _, err := a.collaboration.store.Authenticate("unrelated", "fixture-key"); err == nil {
		t.Fatal("the original authorization scope expanded")
	}

	manifest, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(manifest, []byte(`"Version":2`)) {
		t.Fatal("the draft never migrated", err)
	}
	shards := filepath.Join(dir, "collaboration")
	savedLegacy, err := os.ReadFile(filepath.Join(shards, "legacy-v1.json"))
	if err != nil || !bytes.Equal(savedLegacy, raw) {
		t.Fatal("legacy bytes were not retained exactly", err)
	}
	checkpoint := t.TempDir()
	if err = os.WriteFile(filepath.Join(checkpoint, collaboration.StorageFile), manifest, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.CopyFS(filepath.Join(checkpoint, "collaboration"), os.DirFS(shards)); err != nil {
		t.Fatal(err)
	}
	rollback := t.TempDir()
	rollbackPath := filepath.Join(rollback, collaboration.StorageFile)
	if err = os.WriteFile(rollbackPath, savedLegacy, 0600); err != nil {
		t.Fatal(err)
	}
	old, err := collaboration.Open(rollback)
	if err != nil {
		t.Fatal(err)
	}
	if got := old.Snapshot().Drafts[draftID].Body; got != originalDraft {
		t.Fatal("rollback snapshot differed from the old state", got)
	}
	old.Close()
	if err = os.WriteFile(rollbackPath, manifest, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.CopyFS(filepath.Join(rollback, "collaboration"), os.DirFS(filepath.Join(checkpoint, "collaboration"))); err != nil {
		t.Fatal(err)
	}
	restored, err := collaboration.Open(rollback)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	if got := restored.Snapshot(); !reflect.DeepEqual(got, want) || !strings.Contains(got.Drafts[draftID].Body, "still typing") {
		t.Fatal("restore of the paired backup lost new data", got.Revision, want.Revision)
	}
}
