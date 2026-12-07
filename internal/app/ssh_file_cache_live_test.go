package app

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
	"xggit/internal/detailread"

	"xggit/internal/gitread"
)

// Opt-in against the same read-only fixed commit as the timing fixture. No
// remote script, mutation or artificial Git executable is installed.
func TestRealSSHFileCacheSubscriptions(t *testing.T) {
	host, location := os.Getenv("XGGIT_SSH_DIFF_HOST"), os.Getenv("XGGIT_SSH_DIFF_REPO")
	if host == "" || location == "" {
		t.Skip("set XGGIT_SSH_DIFF_HOST/REPO")
	}
	transport, e := gitread.NewSSHTransport()
	if e != nil {
		t.Fatal(e)
	}
	defer transport.Close()
	cfg, e := transport.Bind(gitread.SSHConfig{Host: host, Adapter: "ssh-native"})
	if e != nil {
		t.Fatal(e)
	}
	base, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	r, e := gitread.Open(gitread.WithSSH(base, cfg), cfg.Location(location))
	if e != nil {
		t.Fatal(e)
	}
	ctx := r.Context(base)
	rev := os.Getenv("XGGIT_SSH_DIFF_REV")
	if rev == "" {
		rev = r.Head
	}
	co, e := r.Commit(ctx, rev)
	if e != nil || len(co.Parents) == 0 {
		t.Fatal(co, e)
	}
	comp := gitread.Comparison{Old: co.Parents[0], New: co.OID}
	files, e := r.Changes(ctx, comp)
	if e != nil {
		t.Fatal(e)
	}
	var f gitread.File
	for _, item := range files {
		if item.Path == "README.md" {
			f = item
			break
		}
	}
	if f.Path == "" {
		t.Fatal("fixture needs changed README.md")
	}
	a := &App{prefs: defaults()}
	defer a.fileCache.close()
	first, cancelFirst := context.WithCancel(ctx)
	defer cancelFirst()
	read := func(ctx context.Context) <-chan payloadResult {
		ch := make(chan payloadResult, 1)
		go func() {
			p, e := a.fileCache.load(ctx, r, detailread.FileRequest{Comparison: comp, Mode: 0, Side: 0, Scope: "", File: f, Limit: gitread.MaxBlob, Strict: true})
			ch <- payloadResult{p, e}
		}()
		return ch
	}
	result := func(ch <-chan payloadResult) payloadResult {
		t.Helper()
		select {
		case r := <-ch:
			return r
		case <-time.After(20 * time.Second):
			t.Fatal("real SSH subscription deadline")
			return payloadResult{}
		}
	}
	left := read(first)
	cacheWait(t, func() bool { return a.fileCache.snapshot().Subscribers == 1 })
	right := read(ctx)
	cacheWait(t, func() bool { return a.fileCache.snapshot().Subscribers == 2 })
	cancelFirst()
	if got := result(left); !errors.Is(got.err, context.Canceled) {
		t.Fatal(got.err)
	}
	peer := result(right)
	if peer.err != nil || len(peer.p.Raw) == 0 {
		t.Fatal(peer.err)
	}
	if s := a.fileCache.snapshot(); s.Coalesced != 1 || s.Entries != 1 {
		t.Fatal(s)
	}
	cached, e := a.fileCache.load(ctx, r, detailread.FileRequest{Comparison: comp, Mode: 0, Side: 0, Scope: "", File: f, Limit: gitread.MaxBlob, Strict: true})
	if e != nil || string(cached.Raw) != string(peer.p.Raw) || a.fileCache.snapshot().Hits != 1 {
		t.Fatal(e, a.fileCache.snapshot())
	}
	// A new, uncached worker still belongs to its transport owner after the
	// original reader's cancellation has been removed from the shared context.
	a.fileCache.clear()
	owner := read(ctx)
	cacheWait(t, func() bool { return a.fileCache.snapshot().Subscribers == 1 })
	transport.Close()
	if got := result(owner); got.err == nil {
		t.Fatal("closed SSH owner returned successful payload")
	}
	if a.fileCache.snapshot().Entries != 0 {
		t.Fatal("owner cancellation cached")
	}
	t.Logf("real shared read: first canceled, peer completed, validated hit, owner close rejected; summary=%+v", a.fileCache.snapshot())
}
