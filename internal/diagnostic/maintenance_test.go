package diagnostic

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func commitMaintenanceFixture(t *testing.T, s *Store, mode string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	scope, err := s.CaptureMaintenance(mode)
	if err != nil {
		t.Fatal(err)
	}
	lease, err := scope.Prepare(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Discard()
	if _, err := lease.Commit(); err != nil {
		t.Fatal(err)
	}
}

func maintenanceStoreFixture(t *testing.T) (*Store, string) {
	t.Helper()
	s := New()
	dir := t.TempDir()
	s.StartDisk(dir)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if !s.Close(ctx) {
			t.Error("maintenance fixture did not close")
		}
	})
	if _, err := s.Archive(context.Background()); err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func TestMaintenanceClaimTransfersPreparationContextAndSerializesWriter(t *testing.T) {
	s, dir := maintenanceStoreFixture(t)
	now := time.Now()
	fresh := maintenanceFixtureEntry(t, 2, now)
	expired := maintenanceFixtureEntry(t, 1, now.AddDate(0, 0, -8))
	path := filepath.Join(dir, "read-current.jsonl")
	original := append(append([]byte{}, expired...), fresh...)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	scope, err := s.CaptureMaintenance("expired")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	lease, err := scope.Prepare(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Discard()
	cancel() // runTask cancels its worker context after the handoff succeeds.
	if data, _ := os.ReadFile(path); !bytes.Equal(data, original) {
		t.Fatal("prepare changed retained records")
	}
	blocked, stop := context.WithTimeout(context.Background(), 30*time.Millisecond)
	_, err = s.Archive(blocked)
	stop()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("writer was not held by the claimed lease", err)
	}
	out, err := lease.Commit()
	if err != nil || !out.Complete || out.MemoryCleared || len(out.Files) != 1 || out.Files[0].Kind != "rewritten" {
		t.Fatal("claimed commit lost actual outcome", out, err)
	}
	if data, _ := os.ReadFile(path); !bytes.Equal(data, fresh) {
		t.Fatal("claimed plan lost its frozen contents")
	}
	if scope.Current() {
		t.Fatal("settled maintenance scope stayed reusable")
	}
	if _, err = s.Archive(context.Background()); err != nil {
		t.Fatal("writer did not resume", err)
	}
}

func TestMaintenanceOfferedCancellationAndClaimedDiscardLeaveSourceIntact(t *testing.T) {
	for _, mode := range []string{"unclaimed", "claimed"} {
		t.Run(mode, func(t *testing.T) {
			s, dir := maintenanceStoreFixture(t)
			path := filepath.Join(dir, "read-current.jsonl")
			original := maintenanceFixtureEntry(t, 1, time.Now().AddDate(0, 0, -8))
			if err := os.WriteFile(path, original, 0600); err != nil {
				t.Fatal(err)
			}
			scope, _ := s.CaptureMaintenance("all")
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var lease *MaintenanceLease
			if mode == "unclaimed" {
				request := &maintenanceRequest{scope: scope, ctx: ctx, reply: make(chan maintenanceReply, 1)}
				scope.sink.queue <- diskMessage{maintenance: request}
				select {
				case reply := <-request.reply:
					if reply.err != nil {
						t.Fatal(reply.err)
					}
					lease = reply.lease
				case <-time.After(3 * time.Second):
					t.Fatal("offer did not arrive")
				}
				cancel()
			} else {
				var err error
				lease, err = scope.Prepare(ctx)
				if err != nil {
					t.Fatal(err)
				}
				lease.Discard()
			}
			select {
			case <-lease.done:
			case <-time.After(3 * time.Second):
				t.Fatal("discard did not release writer")
			}
			if _, err := lease.Commit(); err == nil {
				t.Fatal("discarded lease committed")
			}
			if data, _ := os.ReadFile(path); !bytes.Equal(data, original) {
				t.Fatal("canceled lease changed retained files")
			}
			if _, err := s.Archive(context.Background()); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestMaintenanceAllDropsQueuedAndLateSpansWithoutReplayingReset(t *testing.T) {
	s, _ := maintenanceStoreFixture(t)
	_, finish := s.Begin(context.Background(), "", "git", "log")
	if _, err := s.Archive(context.Background()); err != nil {
		t.Fatal(err)
	}
	scope, _ := s.CaptureMaintenance("all")
	lease, err := scope.Prepare(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Discard()
	_, queued := s.Begin(context.Background(), "", "git", "show")
	queued("ok", 0)
	out, err := lease.Commit()
	if err != nil || !out.Complete || !out.MemoryCleared || out.MemoryRecords != 2 || out.Cut != 2 || out.Epoch != scope.epoch+1 || len(out.Files) == 0 {
		t.Fatal("clear outcome omitted actual memory/files", out, err)
	}
	finish("ok", 0)
	archive, err := s.Archive(context.Background())
	if err != nil || len(archive) != 0 || len(s.Snapshot()) != 0 {
		t.Fatal("old queue or completion resurrected cleared spans", len(archive), err)
	}
	_, future := s.Begin(context.Background(), "", "git", "status")
	future("ok", 0)
	archive, err = s.Archive(context.Background())
	if err != nil || len(archive) != 1 || archive[0].Operation != "status" {
		t.Fatal("old clear reset replayed against later logging", archive, err)
	}
}

func TestMaintenancePartialFileFailurePublishesActualMemoryAndFilePrefix(t *testing.T) {
	s, dir := maintenanceStoreFixture(t)
	_, finish := s.Begin(context.Background(), "", "git", "log")
	finish("ok", 0)
	if _, err := s.Archive(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"read-7.jsonl", "read-6.jsonl"} {
		if err := os.WriteFile(filepath.Join(dir, name), maintenanceFixtureEntry(t, 9, time.Now()), 0600); err != nil {
			t.Fatal(err)
		}
	}
	scope, _ := s.CaptureMaintenance("all")
	lease, err := scope.Prepare(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Discard()
	blocked := filepath.Join(dir, "read-6.jsonl")
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	out, err := lease.Commit()
	if !errors.Is(err, errMaintenanceFileChanged) || out.Complete || !out.MemoryCleared || out.MemoryRecords != 1 || len(out.Files) != 1 || out.Files[0].Name != "read-7.jsonl" || s.Status().Failure != "clear-failed" || len(s.Snapshot()) != 0 {
		t.Fatal("partial effects were lost or falsely completed", out, err, s.Status())
	}
	// A failed explicit clear may not retry deletion through the old epoch path.
	if _, err := s.Archive(context.Background()); err == nil {
		t.Fatal("failed cleanup was hidden by surviving archive read")
	}
	if _, err := os.Stat(filepath.Join(dir, "read-current.jsonl")); err != nil {
		t.Fatal("failure continued clearing a later file", err)
	}
}

func TestMaintenanceScopePolicyChangeAndCloseReleaseClaimedPlan(t *testing.T) {
	for _, mode := range []string{"policy", "close"} {
		t.Run(mode, func(t *testing.T) {
			s, dir := maintenanceStoreFixture(t)
			path := filepath.Join(dir, "read-current.jsonl")
			original := maintenanceFixtureEntry(t, 1, time.Now())
			if err := os.WriteFile(path, original, 0600); err != nil {
				t.Fatal(err)
			}
			scope, _ := s.CaptureMaintenance("all")
			lease, err := scope.Prepare(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer lease.Discard()
			if mode == "policy" {
				cfg := s.Config()
				cfg.Days++
				s.Configure(cfg)
				if _, err := lease.Commit(); !errors.Is(err, ErrMaintenanceChanged) {
					t.Fatal("changed policy committed", err)
				}
			} else {
				ctx, cancel := context.WithTimeout(context.Background(), time.Second)
				defer cancel()
				if !s.Close(ctx) {
					t.Fatal("close waited forever for claimed lease")
				}
				if _, err := lease.Commit(); err == nil {
					t.Fatal("closed lease committed")
				}
			}
			if data, _ := os.ReadFile(path); !bytes.Equal(data, original) {
				t.Fatal("invalidated plan modified old records")
			}
		})
	}
}

func TestMaintenanceMemoryOnlyUsesSameExplicitCommitContract(t *testing.T) {
	s := New()
	_, done := s.Begin(context.Background(), "", "git", "log")
	done("ok", 0)
	scope, _ := s.CaptureMaintenance("all")
	lease, err := scope.Prepare(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Discard()
	if len(s.Snapshot()) != 1 {
		t.Fatal("memory preparation executed clear")
	}
	out, err := lease.Commit()
	if err != nil || !out.Complete || out.Disk || !out.MemoryCleared || out.MemoryRecords != 1 || len(s.Snapshot()) != 0 {
		t.Fatal(out, err)
	}
}

func TestMaintenanceCommittedFenceKeepsOriginalSinkAndVersion(t *testing.T) {
	for _, mode := range []string{"append", "policy", "next-maintenance", "sink"} {
		t.Run(mode, func(t *testing.T) {
			s, _ := maintenanceStoreFixture(t)
			scope, _ := s.CaptureMaintenance("all")
			lease, err := scope.Prepare(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			out, err := lease.Commit()
			if err != nil || scope.Current() || !scope.CurrentAfter(out) {
				t.Fatal("own commit invalidated post-read fence", out, err)
			}
			switch mode {
			case "append":
				_, finish := s.Begin(t.Context(), "", "git", "log")
				finish("ok", 0)
			case "policy":
				cfg := s.Config()
				cfg.Days++
				s.Configure(cfg)
			case "next-maintenance":
				commitMaintenanceFixture(t, s, "expired")
			case "sink":
				if !s.Close(t.Context()) {
					t.Fatal("close")
				}
				s.StartDisk(t.TempDir())
			}
			if scope.CurrentAfter(out) != (mode == "append") {
				t.Fatal("post-read fence borrowed a replacement or rejected normal append", mode)
			}
		})
	}
}

func TestMaintenanceCancellationAfterAdmissionAndDuringPreparation(t *testing.T) {
	// Drive the writer synchronously so cancellation cannot race a real
	// writer's offer. Use a buffered result even if the test times out.
	s := New()
	d := &diskSink{dir: t.TempDir(), queue: make(chan diskMessage)}
	s.sink = d
	scope, err := s.CaptureMaintenance("all")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	result := make(chan maintenanceReply, 1)
	go func() {
		lease, err := scope.Prepare(ctx)
		result <- maintenanceReply{lease: lease, err: err}
	}()
	select {
	case msg := <-d.queue:
		if msg.maintenance == nil {
			t.Fatal("missing request")
		}
		cancel()
	case <-ctx.Done():
		t.Fatal("request not admitted")
	}
	select {
	case got := <-result:
		if got.lease != nil || !errors.Is(got.err, context.Canceled) {
			t.Fatal("awaiting offer", got.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("caller did not observe cancellation")
	}

	// Reusing the canceled scope context must fail before admission, even
	// when a writer would be ready to claim the next request.
	if lease, err := scope.Prepare(ctx); lease != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("canceled before admission", lease, err)
	}

	// A later request can be canceled while the writer closes the active
	// log, before file preparation. It is not a storage failure.
	preparing, stop := context.WithCancel(t.Context())
	defer stop()
	req := &maintenanceRequest{scope: scope, ctx: preparing, reply: make(chan maintenanceReply, 1)}
	_, changed, err := serveMaintenance(req, d, true, func() error { stop(); return nil })
	if err != nil || changed || d.failure.Load() != nil {
		t.Fatal("cancellation changed writer state", err)
	}
	select {
	case got := <-req.reply:
		if got.lease != nil || !errors.Is(got.err, context.Canceled) {
			t.Fatal("preparing", got.err)
		}
	default:
		t.Fatal("writer did not reply")
	}
}
