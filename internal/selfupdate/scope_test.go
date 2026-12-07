package selfupdate

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestScopeIsDetachedAndCloseCannotTransferToReopenedPaths(t *testing.T) {
	m := fixture(t)
	scope, err := m.Capture()
	if err != nil || !scope.Current() {
		t.Fatal("capture", err)
	}
	metadata := scope.Metadata()
	copy := metadata
	copy.Target = "other"
	copy.Version = "other"
	if scope.Metadata() != metadata {
		t.Fatal("metadata returned writable ownership")
	}
	ctx, release, err := scope.Bind(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	m.Close()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("closing manager did not cancel owned IO")
	}
	if scope.Current() {
		t.Fatal("closed scope remained live")
	}
	if _, err := m.Capture(); !errors.Is(err, ErrScopeChanged) {
		t.Fatal("closed manager accepted authority", err)
	}
	if overlapping, err := Open(metadata.Target, metadata.StateDir, metadata.Identity, metadata.Version, metadata.Architecture); err == nil {
		overlapping.Close()
		t.Fatal("new owner overlapped unacknowledged old IO")
	}
	release() // A worker, not a dropped owner callback, acknowledges its IO end.
	fresh, err := Open(metadata.Target, metadata.StateDir, metadata.Identity, metadata.Version, metadata.Architecture)
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	next, err := fresh.Capture()
	if err != nil || !next.Current() || scope.Current() {
		t.Fatal("old capability retargeted reopened owner", err)
	}
	if _, release, err := scope.Bind(t.Context()); !errors.Is(err, ErrScopeChanged) {
		if release != nil {
			release()
		}
		t.Fatal("old scope bound new work", err)
	}
}

func TestScopeParentAndReleaseCancellationKeepManagerAvailable(t *testing.T) {
	m := fixture(t)
	scope, err := m.Capture()
	if err != nil {
		t.Fatal(err)
	}
	parent, cancel := context.WithCancel(t.Context())
	ctx, release, err := scope.Bind(parent)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal(ctx.Err())
	}
	release()
	release()
	if !scope.Current() {
		t.Fatal("task cancellation closed shared manager")
	}
	ctx, release, err = scope.Bind(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	release()
	if ctx.Err() == nil || !scope.Current() {
		t.Fatal("release crossed task ownership")
	}
	if _, release, err = scope.Bind(parent); !errors.Is(err, context.Canceled) {
		if release != nil {
			release()
		}
		t.Fatal("canceled parent admitted work", err)
	}
}

func TestScopeCloseWaitsForEveryWorkerIncludingLateFinalizationIO(t *testing.T) {
	m := fixture(t)
	scope, err := m.Capture()
	if err != nil {
		t.Fatal(err)
	}
	_, firstRelease, err := scope.Bind(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer firstRelease()
	_, lastRelease, err := scope.Bind(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer lastRelease()
	allow := make(chan struct{})
	var unblock sync.Once
	defer unblock.Do(func() { close(allow) })
	result := make(chan error, 1)
	path := filepath.Join(m.Target, "owned-finalization")
	go func() {
		<-allow
		// Verification/rollback can deliberately finish after download cancel.
		// It remains the original owner's IO until this worker releases.
		err := os.WriteFile(path, []byte("old owner settled\n"), 0600)
		lastRelease()
		result <- err
	}()
	m.Close()
	firstRelease()
	metadata := scope.Metadata()
	if premature, err := Open(metadata.Target, metadata.StateDir, metadata.Identity, metadata.Version, metadata.Architecture); err == nil {
		premature.Close()
		t.Fatal("one release relinquished another worker's ownership")
	}
	unblock.Do(func() { close(allow) })
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("late finalization did not finish")
	}
	next, err := Open(metadata.Target, metadata.StateDir, metadata.Identity, metadata.Version, metadata.Architecture)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "old owner settled\n" {
		t.Fatal("new owner preceded actual finalization", err)
	}
}
