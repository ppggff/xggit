package collaboration

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestNumberTargetsAreBoundedAndScopedLikeCopy(t *testing.T) {
	s := &Store{state: NewState(), publicIDs: &publicIDs{publicLedger: publicLedger{Numbers: map[string]uint64{}}}}
	for n := 1; n <= 140; n++ {
		id := fmt.Sprintf("todo-%03d", n)
		s.state.Todos[id] = Todo{ID: id, Space: "here", Title: "private"}
		s.publicIDs.Numbers["todo:"+id] = uint64(n)
	}
	s.state.Todos["foreign"] = Todo{ID: "foreign", Space: "there"}
	s.publicIDs.Numbers["todo:foreign"] = 141
	s.state.Threads["same"] = Thread{ID: "same", Space: "there"}
	s.state.Comments["note"] = Comment{ID: "note", Thread: "same"}
	s.publicIDs.Numbers["thread:same"] = 142
	s.publicIDs.Numbers["comment:note"] = 143
	for _, tc := range []struct {
		space, kind, query string
		limit              int
		want               []string
	}{
		{"here", "todo", "", 3, []string{"todo-001", "todo-002", "todo-003"}},
		{"here", "todo", "#13", 3, []string{"todo-013", "todo-130", "todo-131"}},
		{"here", "todo", "todo-140", 1, []string{"todo-140"}},
		{"there", "thread", "", 1, []string{"same"}}, {"there", "comment", "143", 1, []string{"note"}},
		{"here", "comment", "", 1, nil}, {"here", "thread", "", 1, nil}, {"here", "todo", "foreign", 1, nil},
		{"here", "missing", "", 1, nil}, {"", "todo", "", 1, nil}, {"here", "todo", "", 0, nil},
	} {
		got := s.NumberTargets(tc.space, tc.kind, tc.query, tc.limit)
		if !slices.EqualFunc(got, tc.want, func(v NumberTarget, id string) bool { return v.ID == id }) {
			t.Fatal(tc, got)
		}
		for _, item := range got {
			if item.Number == 0 || s.PublicNumber(tc.space, tc.kind, item.ID) != item.Number {
				t.Fatal("suggested an unavailable object", tc, item)
			}
		}
	}
	s.closed = true
	if len(s.NumberTargets("here", "todo", "", 1)) != 0 {
		t.Fatal("closed store returned candidates")
	}
}

func TestPublicNumbersSurviveBusinessRestore(t *testing.T) {
	dir := t.TempDir()
	legacy := NewState()
	legacy.Todos["shared"] = Todo{ID: "shared", Space: "one", Title: "old task"}
	legacy.Threads["shared"] = Thread{ID: "shared", Space: "two", Root: "shared", Anchor: Anchor{Kind: "line"}}
	legacy.Comments["shared"] = Comment{ID: "shared", Thread: "shared", Body: "old question"}
	legacy.Comments["reply"] = Comment{ID: "reply", Thread: "shared", Parent: "shared", Body: "old reply"}
	legacy.Drafts["draft"] = Draft{ID: "draft", Space: "two", Body: "unpublished"}
	legacy.Grants["reader"] = Grant{ID: "reader", Space: "one", CLIAccess: CLIRead}
	legacy.Authors = map[string]CLIAuthor{}
	for i := range 16 {
		id := fmt.Sprintf("writer-%02d", i)
		legacy.Authors[id] = CLIAuthor{ID: id, ClientID: "reader", Hash: Hash(id)}
	}
	path := filepath.Join(dir, StorageFile)
	writeLegacy := func() {
		t.Helper()
		data, err := json.Marshal(legacy)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	open := func() *Store {
		t.Helper()
		s, err := Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)
		return s
	}
	writeLegacy()
	s := open()
	instance, err := s.PublicIdentity()
	if err != nil || len(instance) != 36 || instance[14] != '4' || !strings.ContainsRune("89ab", rune(instance[19])) {
		t.Fatal(instance, err)
	}
	old := s.NumberedSnapshot()
	todo, thread := old.Todos["shared"].PublicNumber, old.Threads["shared"].PublicNumber
	root, reply := old.Comments["shared"].PublicNumber, old.Comments["reply"].PublicNumber
	seen := map[uint64]bool{todo: true, thread: true, root: true, reply: true}
	if len(seen) != 4 || seen[0] || s.PublicNumber("one", "comment", "shared") != 0 {
		t.Fatal("legacy object identities collided or crossed repositories", todo, thread, root, reply)
	}
	authors := s.MentionableAuthors("one")
	if len(authors) != len(legacy.Authors) || len(s.MentionableAuthors("two")) != 0 {
		t.Fatal("mention candidates crossed repositories", authors)
	}
	for i, author := range authors {
		if author.Number == 0 || i > 0 && authors[i-1].Number >= author.Number {
			t.Fatal("mention candidates out of public number order", authors)
		}
	}
	appendTodo := func(id string) uint64 {
		t.Helper()
		next := s.Snapshot()
		next.Todos[id] = Todo{ID: id, Space: "two", Updated: 500}
		if err := s.Commit(next.Revision, next); err != nil {
			t.Fatal(err)
		}
		return s.PublicNumber("two", "todo", id)
	}
	afterSnapshot := appendTodo("after-snapshot")
	marks, err := s.ReserveMarkNumbers(3)
	if err != nil || len(marks) != 3 || marks[0] <= afterSnapshot || marks[1] != marks[0]+1 || marks[2] != marks[1]+1 {
		t.Fatal("temporary marks did not reserve shared numbers", marks, err)
	}
	s.Close()
	writeLegacy()
	s = open()
	if got, err := s.PublicIdentity(); got != instance || err != nil {
		t.Fatal(got, err)
	}
	if got := s.MentionableAuthors("one"); !slices.Equal(got, authors) {
		t.Fatal("restore changed the numbered mention candidates", got)
	}
	if s.PublicNumber("two", "todo", "after-snapshot") != 0 || s.PublicNumber("one", "todo", "shared") != todo ||
		s.PublicNumber("two", "thread", "shared") != thread || s.PublicNumber("two", "comment", "shared") != root ||
		s.PublicNumber("two", "comment", "reply") != reply || s.Snapshot().Drafts["draft"].Body != "unpublished" {
		t.Fatal("old snapshot displaced a mapping or a draft")
	}
	if got := appendTodo("after-restore"); got <= marks[2] {
		t.Fatal("restored old high water", got, marks)
	}
	if got := appendTodo("after-snapshot"); got != afterSnapshot {
		t.Fatal("returning original object was renumbered", got, afterSnapshot)
	}
	state, _ := s.View("two", 0)
	rows := Entries(state, "two")
	query := fmt.Sprintf(" #%d ", thread)
	if found := FilterEntries(rows, query, "all", ""); len(found) != 1 || found[0].ID != "thread:shared" || rows[0].ID == found[0].ID {
		t.Fatal("exact search did not find the original discussion after sorting", rows, found)
	}
	if found := FilterEntries(rows, fmt.Sprintf("#%d0", thread), "all", ""); len(found) != 0 {
		t.Fatal("prefix matched a different number", found)
	}
}

func TestPublicNumberConcurrentCommits(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	const count = 24
	var wg sync.WaitGroup
	results := make(chan uint64, count)
	for i := range count {
		wg.Go(func() {
			space, id := fmt.Sprintf("repo-%d", i%3), fmt.Sprintf("todo-%d", i)
			for {
				state := s.Snapshot()
				state.Todos[id] = Todo{ID: id, Space: space}
				if err := s.Commit(state.Revision, state); err == ErrConflict {
					continue
				} else if err != nil {
					t.Error(err)
					return
				}
				results <- s.PublicNumber(space, "todo", id)
				return
			}
		})
	}
	wg.Wait()
	close(results)
	seen := map[uint64]bool{}
	for n := range results {
		if n == 0 || seen[n] {
			t.Fatalf("invalid issued number %d", n)
		}
		seen[n] = true
	}
	if len(seen) != count {
		t.Fatalf("issued %d of %d numbers", len(seen), count)
	}
}

func TestPublicNumberRecoversInterruptedReservationAndRejectsLedgerRollback(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	checkpoint := filepath.Join(dir, publicCheckpointFile)
	ledger := filepath.Join(dir, publicLedgerFile)
	read := func(path string) []byte {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	put := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	state := NewState()
	state.Todos["first"] = Todo{ID: "first", Space: "repo"}
	if err := s.Commit(0, state); err != nil {
		t.Fatal(err)
	}
	oldCheckpoint, oldLedger := read(checkpoint), read(ledger)
	state.Todos["second"] = Todo{ID: "second", Space: "repo"}
	if err := s.Commit(1, state); err != nil {
		t.Fatal(err)
	}
	s.Close()
	put(checkpoint, oldCheckpoint)
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if n := s.PublicNumber("repo", "todo", "second"); n != 2 {
		t.Fatal("interrupted reservation did not recover", n)
	}
	s.Close()
	put(ledger, oldLedger)
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.PublicIdentity(); err == nil || s.PublicNumber("repo", "todo", "second") != 0 {
		t.Fatal("untrusted ledger issued a number")
	}
	state = s.Snapshot()
	state.Drafts["draft"] = Draft{ID: "draft", Body: "can still save draft"}
	if err := s.Commit(state.Revision, state); err != nil || s.Snapshot().Drafts["draft"].Body == "" {
		t.Fatal("numbering fault affected draft persistence", err)
	}
}
