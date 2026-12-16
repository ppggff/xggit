package updateexec

import (
	"context"
	"errors"
	"testing"
)

func TestNativeRefusesAnotherTargetWithoutNetworkOrInstallation(t *testing.T) {
	client := NewNative(t.TempDir()+"/different.app", "")
	if candidate, _, err := client.Check(t.Context()); !errors.Is(err, ErrTargetChanged) || candidate != nil {
		t.Fatal("native updater accepted another installation", candidate, err)
	}
	prepared := &nativeCandidate{target: client.Target()}
	progress := 0
	if err := prepared.Install(t.Context(), client.Target(), func(int64, int64) { progress++ }, nil); !errors.Is(err, ErrTargetChanged) || progress != 0 {
		t.Fatal("unowned installer ran", err, progress)
	}
}

func TestNativeCanceledRequestCannotStartExecution(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	client := NewNative("unavailable", "")
	if candidate, _, err := client.Check(ctx); !errors.Is(err, context.Canceled) || candidate != nil {
		t.Fatal(candidate, err)
	}
	var candidate *nativeCandidate
	if err := candidate.Install(ctx, "unavailable", nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestUpdateSourcePrecedenceAndRejection(t *testing.T) {
	localOffer, remoteOffer := &localCandidate{}, &nativeCandidate{}
	bad, offline := errors.New("invalid local manifest"), errors.New("offline")
	for _, tc := range []struct {
		name                  string
		local, remote         Candidate
		localErr, remoteErr   error
		want                  Candidate
		rejected, checkRemote bool
	}{
		{"valid local", localOffer, remoteOffer, nil, nil, localOffer, false, false},
		{"missing or already applied", nil, remoteOffer, nil, nil, remoteOffer, false, true},
		{"bad local", nil, remoteOffer, bad, nil, remoteOffer, true, true},
		{"no remote release", nil, nil, bad, nil, nil, true, true},
		{"both unavailable", nil, nil, bad, offline, nil, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			got, info, err := checkSources(t.Context(), func(context.Context) (Candidate, error) { return tc.local, tc.localErr }, func(context.Context) (Candidate, error) { calls++; return tc.remote, tc.remoteErr })
			if got != tc.want || info.LocalRejected != tc.rejected || err != tc.remoteErr || (calls == 1) != tc.checkRemote || calls > 1 {
				t.Fatal(got, info, err, calls)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	got, info, err := checkSources(ctx, func(context.Context) (Candidate, error) { cancel(); return nil, bad }, func(context.Context) (Candidate, error) {
		t.Fatal("remote started after cancellation")
		return nil, nil
	})
	if got != nil || info.LocalRejected || !errors.Is(err, context.Canceled) {
		t.Fatal(got, info, err)
	}
}
