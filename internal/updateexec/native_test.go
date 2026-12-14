package updateexec

import (
	"context"
	"errors"
	"testing"
)

func TestNativeRefusesAnotherTargetWithoutNetworkOrInstallation(t *testing.T) {
	client := NewNative(t.TempDir()+"/different.app", "")
	if candidate, err := client.Check(t.Context()); !errors.Is(err, ErrTargetChanged) || candidate != nil {
		t.Fatal("native updater accepted another installation", candidate, err)
	}
	prepared := &nativeCandidate{target: client.Target()}
	progress := 0
	if err := prepared.Install(t.Context(), client.Target(), func(int64, int64) { progress++ }); !errors.Is(err, ErrTargetChanged) || progress != 0 {
		t.Fatal("unowned installer ran", err, progress)
	}
}

func TestNativeCanceledRequestCannotStartExecution(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	client := NewNative("unavailable", "")
	if candidate, err := client.Check(ctx); !errors.Is(err, context.Canceled) || candidate != nil {
		t.Fatal(candidate, err)
	}
	var candidate *nativeCandidate
	if err := candidate.Install(ctx, "unavailable", nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
