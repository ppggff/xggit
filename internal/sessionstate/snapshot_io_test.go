package sessionstate

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestCheckpointReadEnforcesLimitOnBytesRead(t *testing.T) {
	const limit = 8192
	for _, size := range []int{0, 1, limit - 1, limit, limit + 1, limit * 3} {
		path := filepath.Join(t.TempDir(), "snapshot")
		data := bytes.Repeat([]byte("y"), size)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		got, err := readCheckpoint(f, limit)
		f.Close()
		if err != nil || !bytes.Equal(got, data[:min(size, limit+1)]) {
			t.Fatal("size limit", size, len(got), err)
		}
	}
	// A stream with no useful size still needs the overflow byte.
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, err = w.Write([]byte("abcdefg")); err != nil {
		t.Fatal(err)
	}
	w.Close()
	got, err := readCheckpoint(r, 4)
	if err != nil || string(got) != "abcde" {
		t.Fatal("streaming limit", len(got), err)
	}
}

func TestPairedSnapshotEncodingAndRecoveryOwnership(t *testing.T) {
	dir := t.TempDir()
	s, _, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	before, old, next := []byte(`{"Version":2}`), []byte("old"), []byte("new")
	for _, raw := range []string{`null`, ` { "draft":"<&>分支", "x":1, "x":2, "n": -1.250e-2 } `, "{\"text\":\"raw\xff\u2028\u2029\"}", `{"list":"` + string(bytes.Repeat([]byte("<&>草稿"), 15000)) + `"}`} {
		after := []byte(raw)
		expected, err := json.Marshal(pairedSnapshot{Version: 1, Before: sha256.Sum256(before), SettingsBefore: sha256.Sum256(old), SettingsAfter: sha256.Sum256(next), Snapshot: after})
		if err != nil {
			t.Fatal(err)
		}
		if err = s.PreparePairedSnapshot(before, after, old, next); err != nil {
			t.Fatal(err)
		}
		clear(after)
		stored, err := os.ReadFile(s.pairedPath())
		if err != nil || !bytes.Equal(expected, stored) {
			t.Fatal("paired envelope differs from the original schema", len(expected), len(stored), err)
		}
		var decoded pairedSnapshot
		if err = json.Unmarshal(expected, &decoded); err != nil {
			t.Fatal(err)
		}
		for range 2 {
			got, pending, err := s.RecoverPairedSnapshot(before, next)
			if err != nil || !pending || !bytes.Equal(got, decoded.Snapshot) {
				t.Fatal("recovery changed after editing earlier output", pending, err)
			}
			clear(got)
		}
		if err = s.ClearPairedSnapshot(); err != nil {
			t.Fatal(err)
		}
	}
}
