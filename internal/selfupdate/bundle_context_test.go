package selfupdate

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestBundleCommandErrorPreservesNativeContextCancellation(t *testing.T) {
	for _, deadline := range []bool{false, true} {
		t.Run(map[bool]string{false: "cancel", true: "deadline"}[deadline], func(t *testing.T) {
			var ctx context.Context
			var cancel context.CancelFunc
			if deadline {
				ctx, cancel = context.WithTimeout(context.Background(), time.Second)
			} else {
				ctx, cancel = context.WithCancel(context.Background())
			}
			defer cancel()
			command, sent := bundleCommand(ctx, "/bin/sleep", "30")
			if err := command.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { command.Process.Kill() })
			if !deadline {
				cancel()
			}
			err := command.Wait()
			expected := context.Canceled
			if deadline {
				expected = context.DeadlineExceeded
			}
			if err == nil || !errors.Is(bundleCommandError(ctx, err, sent.Load()), expected) {
				t.Fatal("native context kill became tool failure", err, bundleCommandError(ctx, err, sent.Load()))
			}
			// A subsequent tool can see the same cancellation before Start.
			next, killed := bundleCommand(ctx, "/bin/sh", "-c", "exit 0")
			err = next.Run()
			if next.Process != nil || killed.Load() || bundleCommandError(ctx, err, killed.Load()) != expected {
				t.Fatal("lost cancellation before starting the next tool", err)
			}
		})
	}
}

func TestBundleCommandErrorDoesNotHideCompletedFailureRacingWithCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	command, sent := bundleCommand(ctx, "/bin/sh", "-c", "exit 7")
	err := command.Run()
	cancel()
	if err == nil || bundleCommandError(ctx, err, sent.Load()) != err || errors.Is(bundleCommandError(ctx, err, sent.Load()), context.Canceled) {
		t.Fatal("business tool failure hidden by later cancellation", err)
	}
}

func TestBundleCommandErrorDoesNotHideSignalFailureBeforeCancel(t *testing.T) {
	for _, signal := range []string{"TERM", "KILL"} {
		t.Run(signal, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			command, sent := bundleCommand(ctx, "/bin/sh", "-c", "kill -"+signal+" $$")
			err := command.Run()
			cancel()
			if err == nil || sent.Load() || bundleCommandError(ctx, err, sent.Load()) != err || errors.Is(bundleCommandError(ctx, err, sent.Load()), context.Canceled) {
				t.Fatal("completed signal failure was hidden by later cancellation", err, sent.Load())
			}
		})
	}
}
