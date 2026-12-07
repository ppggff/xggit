package diagnostic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func maintenanceFixtureEntry(t *testing.T, id uint64, when time.Time) []byte {
	t.Helper()
	e := Entry{Run: "0123456789abcdef01234567", ID: id, Started: when, Repository: "app", Kind: "git", Operation: "log", Result: "ok"}
	if !validEntry(e) {
		t.Fatal("invalid maintenance fixture")
	}
	b, err := json.Marshal(e)
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n')
}

func TestMaintenanceFilesPreparationIsReversibleAndCommitPreservesFreshRecords(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	fresh := maintenanceFixtureEntry(t, 2, now.Add(-time.Hour))
	expired := maintenanceFixtureEntry(t, 1, now.AddDate(0, 0, -8))
	path := filepath.Join(dir, "read-current.jsonl")
	original := append(append([]byte{}, expired...), fresh...)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	plan, err := prepareMaintenanceFiles(context.Background(), dir, Defaults(), "expired", now)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); !bytes.Equal(data, original) {
		t.Fatal("preparation changed retained bytes")
	}
	plan.discard()
	if effects, err := plan.commit(); !errors.Is(err, errMaintenancePlanClosed) || len(effects) != 0 {
		t.Fatal("discarded plan could mutate original files", effects, err)
	}
	if data, _ := os.ReadFile(path); !bytes.Equal(data, original) {
		t.Fatal("discard changed retained bytes")
	}
	if leftovers, _ := filepath.Glob(filepath.Join(dir, ".log-clean-*")); len(leftovers) != 0 {
		t.Fatal("discard leaked staged output", leftovers)
	}
	plan, err = prepareMaintenanceFiles(context.Background(), dir, Defaults(), "expired", now)
	if err != nil {
		t.Fatal(err)
	}
	defer plan.discard()
	effects, err := plan.commit()
	if err != nil || len(effects) != 1 || effects[0].Kind != "rewritten" || effects[0].BeforeBytes != int64(len(original)) || effects[0].AfterBytes != int64(len(fresh)) {
		t.Fatal("commit has no exact file receipt", effects, err)
	}
	if data, _ := os.ReadFile(path); !bytes.Equal(data, fresh) {
		t.Fatal("retention lost fresh records")
	}
}

func TestMaintenanceFilesCommitRetainsRealFailurePrefixAndRejectsReplacement(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	for _, name := range []string{"read-7.jsonl", "read-6.jsonl"} {
		if err := os.WriteFile(filepath.Join(dir, name), maintenanceFixtureEntry(t, 1, now), 0600); err != nil {
			t.Fatal(err)
		}
	}
	plan, err := prepareMaintenanceFiles(context.Background(), dir, Defaults(), "all", now)
	if err != nil {
		t.Fatal(err)
	}
	defer plan.discard()
	second := filepath.Join(dir, "read-6.jsonl")
	if err := os.Remove(second); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(second, 0700); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(second, "keep-child")
	if err := os.WriteFile(child, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	effects, err := plan.commit()
	if !errors.Is(err, errMaintenanceFileChanged) || len(effects) != 1 || effects[0].Name != "read-7.jsonl" || effects[0].Kind != "removed" {
		t.Fatal("failure prefix was lost or invented", effects, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "read-7.jsonl")); !os.IsNotExist(err) {
		t.Fatal("first actual deletion missing", err)
	}
	if data, err := os.ReadFile(child); err != nil || string(data) != "keep" {
		t.Fatal("replacement directory was deleted", err)
	}
}

func TestMaintenanceFilesCancelAndInvalidTargetsCannotChangeRetainedFiles(t *testing.T) {
	for _, mode := range []string{"expired", "all"} {
		t.Run(mode, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "read-current.jsonl")
			original := maintenanceFixtureEntry(t, 1, time.Now())
			if err := os.WriteFile(path, original, 0600); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			cancel()
			if p, err := prepareMaintenanceFiles(ctx, dir, Defaults(), mode, time.Now()); !errors.Is(err, context.Canceled) || p != nil {
				t.Fatal("canceled preparation accepted", err)
			}
			if err := os.Symlink(path, filepath.Join(dir, "read-7.jsonl")); err != nil {
				t.Fatal(err)
			}
			if p, err := prepareMaintenanceFiles(context.Background(), dir, Defaults(), mode, time.Now()); err == nil || p != nil {
				t.Fatal("managed symlink was accepted")
			}
			if data, _ := os.ReadFile(path); !bytes.Equal(data, original) {
				t.Fatal("failed preparation changed original")
			}
		})
	}
}

type maintenanceCancelReader struct {
	in     *bytes.Reader
	cancel context.CancelFunc
}

func (r maintenanceCancelReader) Read(p []byte) (int, error) {
	n, err := r.in.Read(p)
	r.cancel()
	return n, err
}

func TestMaintenanceRetentionComputationHonorsCancellation(t *testing.T) {
	data := maintenanceFixtureEntry(t, 1, time.Now())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, _, err := retainedLogData(ctx, maintenanceCancelReader{bytes.NewReader(data), cancel}, Defaults(), time.Now(), int64(len(data))); !errors.Is(err, context.Canceled) {
		t.Fatal("retention ignored cancellation", err)
	}
}
