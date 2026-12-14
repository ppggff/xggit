package updateexec

import (
	"context"
	"errors"
	"testing"
)

func TestNativeRecoveryRevealRejectsUnownedOrCanceledRequest(t *testing.T) {
	client := NewNative(t.TempDir()+"/unowned.app", "")
	if result, err := client.RevealRecovery(t.Context(), client.Target(), "/unowned/Recover.command"); !errors.Is(err, ErrTargetChanged) || result != (RevealResult{}) {
		t.Fatal("native reveal launched for another app", result, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if result, err := client.RevealRecovery(ctx, client.Target(), "/unowned/Recover.command"); !errors.Is(err, context.Canceled) || result != (RevealResult{}) {
		t.Fatal("canceled reveal launched", result, err)
	}
}
