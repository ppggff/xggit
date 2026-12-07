package collaboration

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCompositeTodoBackupRestoreAndStableItems(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	user := Actor{ID: "u", Kind: "user", Name: "User"}
	apply := func(command string, r Request) Result {
		t.Helper()
		r.Repository, r.RequestID = "r", ID()
		prior := s.Snapshot()
		next, result, err := Prepare(prior, command, r, user, true)
		if err == nil {
			err = s.Commit(prior.Revision, next)
		}
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	parent := apply("todo.create", Request{Title: "Old Todo"})
	other := apply("todo.create", Request{Title: "Another"})
	oldBackup := s.CaptureBackup()
	if s.manifest.Version != storageVersion {
		t.Fatal("ordinary Todo promoted the sharded format")
	}
	q := apply("todo.create", Request{Title: "Composite", TodoType: TodoComposite, ItemChanges: []TodoItemChange{
		{Action: "add", Item: TodoItem{Kind: "todo", Target: parent.ID, Note: "First"}},
		{Action: "add", Item: TodoItem{Kind: "todo", Target: other.ID, Note: "Second"}},
	}})
	original := s.NumberedSnapshot().Todos[q.ID]
	moved := apply("todo.update", Request{Target: q.ID, ExpectedRevision: q.Revision, ItemChanges: []TodoItemChange{
		{Action: "move", ID: original.Items[1].ID, Position: 1},
	}})
	if s.manifest.Version != compositeStorageVersion {
		t.Fatal("composite publish did not protect the new format from old writers")
	}
	var backup bytes.Buffer
	if err := s.CaptureBackup()(&backup); err != nil {
		t.Fatal(err)
	}
	var marker struct{ Version int }
	if err := json.Unmarshal(backup.Bytes(), &marker); err != nil || marker.Version != compositeStorageVersion {
		t.Fatal("backup does not carry the compatibility boundary", marker, err)
	}
	s.Close()
	reopen := func(backup *bytes.Buffer) {
		t.Helper()
		if backup != nil {
			if err := os.WriteFile(filepath.Join(dir, StorageFile), backup.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
		}
		s, err = Open(dir)
		if err != nil {
			t.Fatal(err)
		}
	}
	reopen(nil)
	actual := s.NumberedSnapshot().Todos[q.ID]
	if actual.Items[0] != original.Items[1] || actual.Items[1] != original.Items[0] {
		t.Fatal("reopen changed item identity or order", actual.Items)
	}
	apply("todo.update", Request{Target: q.ID, ExpectedRevision: moved.Revision, ItemChanges: []TodoItemChange{
		{Action: "remove", ID: original.Items[1].ID},
	}})
	if s.Snapshot().Todos[other.ID].ID == "" {
		t.Fatal("removed reference took its source with it")
	}
	s.Close()
	reopen(&backup)
	actual = s.NumberedSnapshot().Todos[q.ID]
	if actual.Items[0] != original.Items[1] || actual.Items[1] != original.Items[0] || actual.Type != TodoComposite {
		t.Fatal("backup restore lost the unchanged identifiers", actual)
	}
	s.Close()
	backup.Reset()
	if err := oldBackup(&backup); err != nil {
		t.Fatal(err)
	}
	reopen(&backup)
	old := s.NumberedSnapshot()
	if old.Todos[q.ID].ID != "" || old.Todos[parent.ID].Type != "" || len(old.Todos[parent.ID].Items) != 0 {
		t.Fatal("pre-composite backup did not restore old ordinary data", old)
	}
	next := apply("todo.create", Request{Title: "After restore", TodoType: TodoComposite, ItemChanges: []TodoItemChange{
		{Action: "add", Item: TodoItem{Kind: "todo", Target: parent.ID}},
	}})
	number := s.NumberedSnapshot().Todos[next.ID].Items[0].PublicNumber
	if number <= max(original.Items[0].PublicNumber, original.Items[1].PublicNumber) {
		t.Fatal("restored older data reused a published item number", number)
	}
}
