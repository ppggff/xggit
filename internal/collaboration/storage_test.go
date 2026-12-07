package collaboration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestShardedStorageMigratesWithoutLosingRecords(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, StorageFile)
	legacy := copyFixture()
	legacy.Revision = 7
	legacy.Todos["other"] = Todo{ID: "other", Space: "another-repo", Title: "Leave this shard alone"}
	legacy.Grants["legacy"] = Grant{ID: "legacy", Space: "r", Name: "Client", Hash: Hash("key"), StatusWrite: true}
	data, err := json.MarshalIndent(legacy, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if !reflect.DeepEqual(store.Snapshot(), legacy) {
		t.Fatal("legacy revision or records changed when opened")
	}
	if raw, err := os.ReadFile(path); err != nil || !bytes.Equal(raw, data) {
		t.Fatal("a read-only open modified the legacy file", err)
	}
	captured := store.CaptureBackup()
	want := store.Snapshot()
	want.Todos["new"] = Todo{ID: "new", Space: "r"}
	if err = store.Commit(legacy.Revision, want); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(filepath.Join(store.storageDir(), "legacy-v1.json")); err != nil || !bytes.Equal(raw, data) {
		t.Fatal("missing exact legacy backup", err)
	}
	if len(store.manifest.Shards) < 7 {
		t.Fatal("migration left multiple collections in a single file", store.manifest.Shards)
	}
	unchanged := store.manifest.Shards["todos/"+Hash("another-repo")]
	info, err := os.Stat(store.objectPath(unchanged))
	if err != nil {
		t.Fatal(err)
	}
	next := store.Snapshot()
	draft := next.Drafts["d"]
	draft.Body = "new unsent text"
	next.Drafts[draft.ID] = draft
	if err := store.Commit(next.Revision, next); err != nil {
		t.Fatal(err)
	}
	same, err := os.Stat(store.objectPath(unchanged))
	if err != nil || store.manifest.Shards["todos/"+Hash("another-repo")] != unchanged || !os.SameFile(info, same) {
		t.Fatal("draft save rewrote the unrelated repository", err)
	}
	var archived bytes.Buffer
	if err := captured(&archived); err != nil {
		t.Fatal(err)
	}
	var snapshot State
	if err := json.Unmarshal(archived.Bytes(), &snapshot); err != nil || !reflect.DeepEqual(snapshot, legacy) {
		t.Fatal("backup writer changed after later transactions", err)
	}
	final := store.Snapshot()
	store.Close()
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if !reflect.DeepEqual(reopened.Snapshot(), final) {
		t.Fatal("reopen did not reconstruct the committed revision")
	}
	if _, allowStatus, err := reopened.Authenticate("r", "key"); err != nil || !allowStatus {
		t.Fatal("legacy grant changed its access", err)
	}
	if _, _, err := reopened.Authenticate("another-repo", "key"); err == nil {
		t.Fatal("legacy grant expanded to another repository")
	}
}

func TestShardedStorageManifestFailureDoesNotPublishAnyPart(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	if err = s.Commit(0, copyFixture()); err != nil {
		t.Fatal(err)
	}
	before := s.Snapshot()
	manifestPath := filepath.Join(dir, StorageFile)
	safe := manifestPath + ".test-held"
	if err = os.Rename(manifestPath, safe); err != nil {
		t.Fatal(err)
	}
	if err = os.Mkdir(manifestPath, 0700); err != nil {
		t.Fatal(err)
	}
	next := s.Snapshot()
	delete(next.Drafts, "d")
	next.Comments["new"] = Comment{ID: "new", Thread: "th", Body: "publication"}
	next.Receipts["once"] = Receipt{Fingerprint: "publish"}
	if err = s.Commit(before.Revision, next); err == nil {
		t.Fatal("commit accepted a failed manifest replacement")
	}
	if !reflect.DeepEqual(s.Snapshot(), before) {
		t.Fatal("unpublished shards escaped into memory")
	}
	if err = os.Remove(manifestPath); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(safe, manifestPath); err != nil {
		t.Fatal(err)
	}
	s.Close()
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if !reflect.DeepEqual(reopened.Snapshot(), before) {
		t.Fatal("unpublished comment or receipt escaped, or the draft was consumed")
	}
	objects, err := os.ReadDir(reopened.storageDir())
	if err != nil || len(objects) != len(retainedObjects(reopened.manifest)) {
		t.Fatal("abandoned shards were not reclaimed after reopening", err)
	}
	if err = reopened.Commit(before.Revision, next); err != nil {
		t.Fatal("retry failed", err)
	}
	if state := reopened.Snapshot(); state.Comments["new"].Body == "" || state.Receipts["once"].Fingerprint == "" || len(state.Drafts) != 0 {
		t.Fatal("retry did not publish all parts", state.Revision)
	}
}

func TestShardedStorageSupportsTotalSizeAboveLegacyLimit(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	next := NewState()
	patch := strings.Repeat("x", MaxBytes/2+100)
	for i := range 2 {
		id := fmt.Sprint(i)
		next.Drafts[id] = Draft{ID: id, Space: "repo-" + id, Anchor: Anchor{Patch: patch}}
	}
	if err := s.Commit(0, next); err != nil {
		t.Fatal("independent repositories hit a shared size limit", err)
	}
	s.Close()
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if got := reopened.Snapshot(); len(got.Drafts) != 2 || got.Drafts["0"].Anchor.Patch != patch || got.Drafts["1"].Anchor.Patch != patch {
		t.Fatal("large drafts did not survive reopening")
	}
}

func TestShardedStorageRefusesMissingOrCorruptShard(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Commit(0, copyFixture()); err != nil {
		t.Fatal(err)
	}
	digest := s.manifest.Shards["todos/"+Hash("r")]
	s.Close()
	if err = os.WriteFile(s.objectPath(digest), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if other, err := Open(dir); err == nil {
		other.Close()
		t.Fatal("opened as a partial or empty store despite corrupt shard")
	}
	if err = os.Remove(s.objectPath(digest)); err != nil {
		t.Fatal(err)
	}
	if other, err := Open(dir); err == nil {
		other.Close()
		t.Fatal("opened as a partial or empty store despite missing shard")
	}
}

func BenchmarkDraftStorage(b *testing.B) {
	for _, count := range []int{100, 3000, 30000} {
		for _, format := range []string{"whole", "shards"} {
			b.Run(fmt.Sprintf("%d/%s", count, format), func(b *testing.B) {
				dir := b.TempDir()
				store, err := Open(dir)
				if err != nil {
					b.Fatal(err)
				}
				defer store.Close()
				state := NewState()
				body := strings.Repeat("comment content ", 18)
				for i := range count {
					thread := fmt.Sprint(i)
					state.Threads[thread] = Thread{ID: thread, Space: "large-repo", Root: thread + "/0"}
					for j := range 3 {
						id := fmt.Sprintf("%s/%d", thread, j)
						state.Comments[id] = Comment{ID: id, Thread: thread, Body: body}
					}
				}
				state.Drafts["draft"] = Draft{ID: "draft", Space: "large-repo"}
				if format == "shards" {
					if err := store.Commit(0, state); err != nil {
						b.Fatal(err)
					}
				}
				path := filepath.Join(dir, StorageFile)
				for i := 0; b.Loop(); i++ {
					draft := state.Drafts["draft"]
					draft.Body = fmt.Sprint("unsent text at edit ", i)
					state.Drafts["draft"] = draft
					if format == "shards" {
						if err := store.Commit(uint64(i+1), state); err != nil {
							b.Fatal(err)
						}
					} else {
						// The benchmark's 30k case deliberately compares the
						// writing cost beyond the old format's size ceiling.
						payload, err := json.Marshal(Clone(state))
						if err != nil {
							b.Fatal(err)
						}
						if err := writeAtomicStorage(path, payload); err != nil {
							b.Fatal(err)
						}
						if err := syncStorageDir(dir); err != nil {
							b.Fatal(err)
						}
					}
				}
			})
		}
	}
}
