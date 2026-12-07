package operation

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func publicationRecord(s *Store, request, parent, root string) string {
	id := s.Begin("command-sequence", request, "repo", "/repo", []byte(`{"stage":"before"}`))
	s.Command(id, "commands.test", "test", request, nil, 0)
	s.LinkCommand(id, parent, root, "step", 1)
	s.Capture(id, request, "commands.test", "dedicated")
	return id
}

func TestPublicationAtomicAncestorSnapshotsUniqueRawReceiptsAndInterruptedRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	root := publicationRecord(s, "root", "", "root")
	nested := publicationRecord(s, "nested", "root", "root")
	leaf := publicationRecord(s, "leaf", "nested", "root")
	unrelated := publicationRecord(s, "unrelated", "", "unrelated")
	after := []byte(`{"stage":"actual prefix"}`)
	receipt := testReceipt("leaf", 1)
	revision := s.Revision()
	if s.ObservePublication(leaf, "commands.test", receipt, after, []string{unrelated}) || s.Revision() != revision {
		t.Fatal("unrelated ancestor accepted")
	}
	if !s.ObservePublication(leaf, "commands.test", receipt, after, []string{nested, root}) || s.Revision() != revision+1 {
		t.Fatal("actual effect and ancestors did not publish together")
	}
	if s.ObservePublication(leaf, "commands.test", receipt, []byte(`{"stage":"later draft"}`), []string{nested, root}) || s.Revision() != revision+1 {
		t.Fatal("duplicate changed retained publication")
	}
	after[2], receipt.Effects[0].After[2] = 'X', 'X'
	before := s.Snapshot()
	for _, r := range before[:3] {
		if !r.AfterApplied || string(r.After) != `{"stage":"actual prefix"}` || r.Receipts.Summary().Count != 1 || validateReceipts(r.Receipts) != nil {
			t.Fatal("running ancestor lost actual receipt or snapshot", r.ID, r.Receipts)
		}
	}
	closeStore(t, s) // No Finish: simulate an interrupted command with effects.
	data, err := os.ReadFile(filepath.Join(dir, "history.json"))
	if err != nil {
		t.Fatal(err)
	}
	var raw document
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, r := range raw.Records {
		for _, execution := range r.Receipts.Executions {
			if seen[execution.ID] {
				t.Fatal("projection was persisted as duplicate raw execution")
			}
			seen[execution.ID] = true
		}
	}
	if len(raw.Records[0].Receipts.Items) != 0 || len(raw.Records[2].Receipts.Items) != 1 {
		t.Fatal("raw ownership changed")
	}
	fresh := Open(dir)
	defer closeStore(t, fresh)
	if fresh.Status() != "" {
		t.Fatal(fresh.Status())
	}
	for i, r := range fresh.Snapshot()[:3] {
		if r.Status != "interrupted" || !r.AfterApplied || !reflect.DeepEqual(r.After, before[i].After) || !reflect.DeepEqual(r.Receipts, before[i].Receipts) {
			t.Fatal("restart lost prefix or replayed an operation", r.ID, r.Status)
		}
	}
	h, _ := fresh.ReceiptSnapshot(root)
	h.Items[0].Effects[0].After[2] = 'Y'
	if actual, _ := fresh.ReceiptSnapshot(root); string(actual.Items[0].Effects[0].After) != `{"visible":true}` {
		t.Fatal("projection leaked writable state")
	}
}

func TestPublicationProjectionBoundsDisabledChildrenAndClear(t *testing.T) {
	s := New()
	root := publicationRecord(s, "root", "", "root")
	for i := 0; i < MaxReceiptExecutions+4; i++ {
		request := fmt.Sprintf("leaf-%d", i)
		leaf := publicationRecord(s, request, "root", "root")
		if !s.ObservePublication(leaf, "commands.test", testReceipt(request, 1), []byte(`{"actual":true}`), []string{root}) {
			t.Fatal("publication rejected")
		}
	}
	h, _ := s.ReceiptSnapshot(root)
	if len(h.Executions) != MaxReceiptExecutions || len(h.Items) != MaxReceiptExecutions-1 || !h.Untracked || validateReceipts(h) != nil {
		t.Fatal("unbounded or invented aggregate", h.Summary())
	}
	// A child admitted while recording is disabled still publishes under the
	// nearest existing ancestor; no synthetic child record is created.
	s.SetEnabled(false)
	if s.Begin("search", "disabled", "", "", nil) != "" {
		t.Fatal("disabled recording")
	}
	count := len(s.Snapshot())
	if !s.ObservePublication(root, "history.search", testReceipt("unrecorded-child", 1), []byte(`{"prefix":"disabled child"}`), nil) || len(s.Snapshot()) != count {
		t.Fatal("recording preference changed business fact capture")
	}
	s.Clear()
	if s.ObservePublication(root, "history.search", testReceipt("late", 1), []byte(`{}`), nil) || len(s.Snapshot()) != 0 {
		t.Fatal("cleared record resurrected")
	}
}
