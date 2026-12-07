package operation

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func testReceipt(execution string, sequence uint64) Receipt {
	return Receipt{ExecutionID: execution, Sequence: sequence, CommittedToken: ReceiptToken{Run: "run-a", Revision: sequence}, Effects: []Effect{{Kind: "panel.opened", Before: json.RawMessage(`{"visible":false}`), After: json.RawMessage(`{"visible":true}`)}}}
}

func TestReceiptCaptureDedupDetachedRoundTripAndInterrupted(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	id := s.Begin("layout", "panel", "", "", nil)
	if !s.Capture(id, "execution-a", "layout.panel", "dedicated") {
		t.Fatal("capture unavailable")
	}
	r := testReceipt("execution-a", 1)
	if !s.AppendReceipt(id, r) {
		t.Fatal("receipt unavailable")
	}
	revision := s.Revision()
	r.Effects[0].After[2] = 'X'
	if s.AppendReceipt(id, testReceipt("execution-a", 1)) || s.Revision() != revision {
		t.Fatal("duplicate caused another write")
	}
	if !s.Capture(id, "execution-b", "commands.open", "compatibility") || !s.AppendReceipt(id, testReceipt("execution-b", 1)) {
		t.Fatal("nested execution not retained")
	}
	h, _ := s.ReceiptSnapshot(id)
	if h.Summary().Count != 2 || string(h.Items[0].Effects[0].After) != `{"visible":true}` {
		t.Fatal(h)
	}
	h.Items[0].Effects[0].After[2] = 'Y'
	copy, _ := s.ReceiptSnapshot(id)
	if string(copy.Items[0].Effects[0].After) != `{"visible":true}` {
		t.Fatal("query aliases persistence")
	}
	other := s.Begin("layout", "other", "", "", nil)
	if s.Capture(other, "execution-a", "layout.panel", "dedicated") {
		t.Fatal("same execution attached to two records")
	}
	closeStore(t, s)
	data, _ := os.ReadFile(filepath.Join(dir, "history.json"))
	var doc document
	if json.Unmarshal(data, &doc) != nil || doc.Version != 2 {
		t.Fatal("receipt document is not protected from old writer")
	}
	fresh := Open(dir)
	defer closeStore(t, fresh)
	got, found := fresh.ReceiptSnapshot(id)
	if !found || fresh.Status() != "" || !reflect.DeepEqual(copy, got) || fresh.Snapshot()[0].Status != "interrupted" {
		t.Fatal("restart lost committed effects or reran command", fresh.Status(), got)
	}
	if fresh.AppendReceipt(id, testReceipt("execution-a", 1)) {
		t.Fatal("dedup cursor lost on restart")
	}
}

func TestReceiptBudgetsGapsDisabledClearAndEviction(t *testing.T) {
	s := New()
	id := s.Begin("layout", "panel", "", "", nil)
	s.Capture(id, "execution-a", "layout.panel", "dedicated")
	tooLarge := testReceipt("execution-a", 1)
	tooLarge.Effects[0].After = json.RawMessage(`{"text":"` + strings.Repeat("x", MaxReceiptBytes) + `"}`)
	s.AppendReceipt(id, tooLarge)
	seq := uint64(3) // A gap is marked; it is not fabricated as an actual effect.
	s.AppendReceipt(id, testReceipt("execution-a", seq))
	if s.AppendReceipt(id, tooLarge) {
		t.Fatal("omitted duplicate accepted")
	}
	s.SetEnabled(false) // Already-admitted executions retain their late facts.
	if s.Begin("layout", "", "", "", nil) != "" || !s.AppendReceipt(id, testReceipt("execution-a", 4)) {
		t.Fatal("recording switch changed admitted execution")
	}
	h, _ := s.ReceiptSnapshot(id)
	if h.Summary().Count != 2 || h.Summary().Omitted != 2 || validateReceipts(h) != nil {
		t.Fatal(h)
	}
	for n := uint64(5); n < 100; n++ {
		s.AppendReceipt(id, testReceipt("execution-a", n))
	}
	h, _ = s.ReceiptSnapshot(id)
	if len(h.Items) > MaxReceipts || h.Summary().Omitted != 99-uint64(len(h.Items)) || validateReceipts(h) != nil {
		t.Fatal("capacity not represented", h)
	}
	s.Clear()
	if s.AppendReceipt(id, testReceipt("execution-a", 100)) || s.Capture(id, "execution-b", "layout.panel", "dedicated") || len(s.Snapshot()) != 0 {
		t.Fatal("cleared record resurrected")
	}
	s.SetEnabled(true)
	id = s.Begin("layout", "", "", "", nil)
	s.Capture(id, "evicted", "layout.panel", "dedicated")
	for n := 0; n < Capacity; n++ {
		s.Begin("layout", "", "", "", nil)
	}
	if s.AppendReceipt(id, testReceipt("evicted", 1)) {
		t.Fatal("evicted record resurrected")
	}
}

func TestReceiptPayloadAndExecutionBudgetsAlwaysReopen(t *testing.T) {
	dir := t.TempDir()
	s := Open(dir)
	id := s.Begin("layout", "", "", "", nil)
	for i := 0; i < MaxReceiptExecutions+2; i++ {
		execution := strings.Repeat("x", 78) + string(rune('A'+i))
		s.Capture(id, execution, strings.Repeat("c", 128), "compatibility")
		for seq := uint64(1); seq <= 2; seq++ {
			r := testReceipt(execution, seq)
			r.Effects[0].After = json.RawMessage(`{"text":"` + strings.Repeat("y", 12<<10) + `"}`)
			s.AppendReceipt(id, r)
		}
	}
	h, _ := s.ReceiptSnapshot(id)
	b, _ := json.Marshal(h)
	if !h.Untracked || len(h.Executions) != MaxReceiptExecutions || len(b) > MaxReceiptHistory || h.Summary().Omitted == 0 || validateReceipts(h) != nil {
		t.Fatal("bounded capture invalid", h.Summary(), len(b))
	}
	closeStore(t, s)
	fresh := Open(dir)
	defer closeStore(t, fresh)
	got, _ := fresh.ReceiptSnapshot(id)
	if fresh.Status() != "" || !reflect.DeepEqual(h, got) {
		t.Fatal("writer generated unreadable data", fresh.Status())
	}
}

func TestReceiptV1MigrationNoEagerWriteAndUnknownDataProtection(t *testing.T) {
	dir := t.TempDir()
	legacy := Record{Version: 1, ID: "legacy", Kind: "layout", Started: time.Now(), Status: "succeeded", AfterApplied: true}
	path := filepath.Join(dir, "history.json")
	data, _ := json.Marshal(document{Version: 1, Records: []Record{legacy}})
	os.WriteFile(path, data, 0600)
	s := Open(dir)
	if h, found := s.ReceiptSnapshot(legacy.ID); !found || h != nil || h.Summary().Available {
		t.Fatal("legacy snapshot fabricated receipts")
	}
	closeStore(t, s)
	after, _ := os.ReadFile(path)
	if string(after) != string(data) {
		t.Fatal("opening migrated a file eagerly")
	}
	s = Open(dir)
	id := s.Begin("layout", "", "", "", nil)
	s.Capture(id, "new", "layout.panel", "dedicated")
	s.AppendReceipt(id, testReceipt("new", 1))
	closeStore(t, s)
	fresh := Open(dir)
	if fresh.Status() != "" || len(fresh.Snapshot()) != 2 || fresh.Snapshot()[0].Receipts != nil {
		t.Fatal("mixed legacy/new history lost", fresh.Status())
	}
	closeStore(t, fresh)
	valid, _ := os.ReadFile(path)
	for _, mutate := range []func(*document){
		func(d *document) { d.Version = 99 },
		func(d *document) { d.Records[1].Receipts.Version = 99 },
		func(d *document) {
			d.Records[1].Receipts.Items = append(d.Records[1].Receipts.Items, d.Records[1].Receipts.Items[0])
		},
		func(d *document) { d.Records[1].Receipts.Executions[0].Omitted = 1 },
	} {
		var doc document
		json.Unmarshal(valid, &doc)
		mutate(&doc)
		bad, _ := json.Marshal(doc)
		os.WriteFile(path, bad, 0600)
		protected := Open(dir)
		if protected.Status() != "read-failed" {
			t.Fatal("unknown/corrupt receipts silently discarded")
		}
		protected.Begin("layout", "", "", "", nil)
		closeStore(t, protected)
		got, _ := os.ReadFile(path)
		if string(got) != string(bad) {
			t.Fatal("unsupported file overwritten")
		}
	}
}
