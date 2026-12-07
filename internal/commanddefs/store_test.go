package commanddefs

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestDefinitionStoreRoundTripLockAndDetachedOpaqueRecords(t *testing.T) {
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	if _, e = Open(dir); e == nil {
		t.Fatal("second writer admitted")
	}
	if _, e = os.Stat(filepath.Join(dir, "definitions.json")); !os.IsNotExist(e) {
		t.Fatal("empty startup wrote config", e)
	}
	rows, key := s.Snapshot()
	if len(rows) != 0 || key != "missing" {
		t.Fatal(rows, key)
	}
	unknown := json.RawMessage(`{"version":9,"id":"user.future","custom":{"keep":[1,2,3]}}`)
	if e = s.Replace(key, []json.RawMessage{unknown}); e != nil {
		t.Fatal(e)
	}
	saved, next := s.Snapshot()
	saved[0][0] = 'X'
	again, _ := s.Snapshot()
	if !json.Valid(again[0]) {
		t.Fatal("snapshot aliases")
	}
	if e = s.Replace(key, again); e == nil {
		t.Fatal("old collection token accepted")
	}
	s.Close()
	b, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer b.Close()
	got, loaded := b.Snapshot()
	var before, after any
	_ = json.Unmarshal(unknown, &before)
	_ = json.Unmarshal(got[0], &after)
	x, _ := json.Marshal(before)
	y, _ := json.Marshal(after)
	if !bytes.Equal(x, y) || loaded != next {
		t.Fatal("opaque record lost")
	}
}
func TestDefinitionStoreProtectsUnknownCorruptAndOversizedDocuments(t *testing.T) {
	for _, data := range []string{`{}`, `null`, `{"version":9,"records":[]}`, `{"version":1,"records":null}`, `{"version":1,"records":[],"future":true}`, `{"version":1,"records":[]} {}`, string(bytes.Repeat([]byte("x"), MaxBytes+1))} {
		dir := t.TempDir()
		path := filepath.Join(dir, "definitions.json")
		if e := os.WriteFile(path, []byte(data), 0600); e != nil {
			t.Fatal(e)
		}
		if s, e := Open(dir); e == nil {
			s.Close()
			t.Fatal("bad document admitted")
		}
		got, _ := os.ReadFile(path)
		if string(got) != data {
			t.Fatal("bad input overwritten")
		}
	}
}
func TestDefinitionStoreExternalEditsAndWriteFailureAreAtomic(t *testing.T) {
	dir := t.TempDir()
	s, e := Open(dir)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	_, key := s.Snapshot()
	row := []json.RawMessage{json.RawMessage(`{"version":1}`)}
	// The destination directory makes the final rename fail without permissions
	// assumptions (tests can also run as root).
	path := filepath.Join(dir, "definitions.json")
	if e = os.Mkdir(path, 0700); e != nil {
		t.Fatal(e)
	}
	if e = s.Replace(key, row); e == nil {
		t.Fatal("failed destination changed config")
	}
	if got, k := s.Snapshot(); len(got) != 0 || k != key {
		t.Fatal("failed write changed snapshot")
	}
	if e = os.Remove(path); e != nil {
		t.Fatal(e)
	}
	if e = s.Replace(key, row); e != nil {
		t.Fatal(e)
	}
	old, k := s.Snapshot()
	external := []byte(`{"version":1,"records":[{"external":true}]}`)
	if e = os.WriteFile(path, external, 0600); e != nil {
		t.Fatal(e)
	}
	if e = s.Replace(k, []json.RawMessage{}); e == nil {
		t.Fatal("external change overwritten")
	}
	got, _ := os.ReadFile(path)
	if !bytes.Equal(got, external) {
		t.Fatal("external data lost")
	}
	if rows, key2 := s.Snapshot(); key2 != k || !bytes.Equal(rows[0], old[0]) {
		t.Fatal("failure replaced live data")
	}
}
func TestDefinitionStoreRecordBudgets(t *testing.T) {
	s, e := Open(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	_, key := s.Snapshot()
	for _, rows := range [][]json.RawMessage{nil, make([]json.RawMessage, MaxRecords+1), {json.RawMessage(`{`)}, {json.RawMessage(`"` + string(bytes.Repeat([]byte("x"), MaxRecordBytes)) + `"`)}} {
		if e = s.Replace(key, rows); e == nil {
			t.Fatal("invalid budget admitted")
		}
	}
}

func TestDefinitionStoreFinalBytesBoundaryReopens(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	rows := make([]json.RawMessage, 32)
	for i := 0; i < 31; i++ {
		rows[i] = json.RawMessage(`"` + string(bytes.Repeat([]byte("x"), MaxRecordBytes-2)) + `"`)
	}
	rows[31] = json.RawMessage(`""`)
	data, _ := json.MarshalIndent(Document{Version, rows}, "", "  ")
	padding := MaxBytes - len(data)
	rows[31] = json.RawMessage(`"` + string(bytes.Repeat([]byte("x"), padding)) + `"`)
	_, key := s.Snapshot()
	if err = s.Replace(key, rows); err == nil {
		t.Fatal("accepted final newline beyond read limit")
	}
	rows[31] = json.RawMessage(`"` + string(bytes.Repeat([]byte("x"), padding-1)) + `"`)
	if err = s.Replace(key, rows); err != nil {
		t.Fatal(err)
	}
	body, _ := os.ReadFile(filepath.Join(dir, "definitions.json"))
	if len(body) != MaxBytes {
		t.Fatal("boundary fixture", len(body))
	}
	s.Close()
	next, err := Open(dir)
	if err != nil {
		t.Fatal("accepted file cannot reopen", err)
	}
	next.Close()
}
func TestDefinitionAtomicReplacementRechecksAfterTemporaryWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "definitions.json")
	old := []byte(`{"old":true}`)
	external := []byte(`{"external":true}`)
	if err := os.WriteFile(path, old, 0600); err != nil {
		t.Fatal(err)
	}
	err := atomicWrite(path, []byte(`{"candidate":true}`), func() error {
		if e := os.WriteFile(path, external, 0600); e != nil {
			return e
		}
		got, e := read(path)
		if e != nil {
			return e
		}
		if !bytes.Equal(got, old) {
			return os.ErrExist
		}
		return nil
	})
	if err == nil {
		t.Fatal("late external edit overwritten")
	}
	got, _ := os.ReadFile(path)
	if !bytes.Equal(got, external) {
		t.Fatal("external edit lost")
	}
	temporary, _ := filepath.Glob(filepath.Join(dir, ".definitions-*"))
	if len(temporary) != 0 {
		t.Fatal("failed replacement left temporary data")
	}
}
