package gitread

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path"
	"testing"
	"time"
)

func nativeLiveFixture(t *testing.T) (string, string) {
	t.Helper()
	file := os.Getenv("XGGIT_NATIVE_FIXTURE")
	if file == "" {
		t.Skip("explicit owned native files fixture required")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var receipt struct{ Host, Repo string }
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Host == "" || receipt.Repo == "" {
		t.Fatal("invalid fixture receipt")
	}
	return receipt.Host, receipt.Repo
}
func TestRealNativeFilesParityAndReadOnly(t *testing.T) {
	host, location := nativeLiveFixture(t)
	transport, err := NewSSHTransport()
	if err != nil {
		t.Fatal(err)
	}
	defer transport.Close()
	cfg, err := transport.Bind(SSHConfig{Host: host})
	if err != nil {
		t.Fatal(err)
	}
	helper, err := Open(WithSSH(context.Background(), cfg), cfg.Location(location))
	if err != nil {
		t.Fatal(err)
	}
	before := map[string][]byte{}
	for _, name := range []string{"HEAD", "config", "index", "shallow"} {
		raw, err := helper.remoteFS(context.Background(), "read", helper.Common, name, MaxOutput)
		if err != nil {
			t.Fatal(err)
		}
		before[name] = raw
	}
	defer func() {
		for name, want := range before {
			raw, err := helper.remoteFS(context.Background(), "read", helper.Common, name, MaxOutput)
			if err != nil || !bytes.Equal(raw, want) {
				t.Errorf("metadata changed: %s %v", name, err)
			}
		}
	}()
	for _, variant := range []string{"sftp", "tools"} {
		t.Run(variant, func(t *testing.T) {
			candidate := cfg
			candidate.Adapter = "ssh-native"
			candidate.Python = "must not be validated or run"
			if variant == "tools" {
				candidate.sftpSubsystem = "xggit-qa-unavailable-subsystem"
			}
			b := NewBinding(Executor{SSH: candidate})
			ctx := WithBinding(context.Background(), b)
			r, err := Open(ctx, candidate.Location(location))
			if err != nil {
				t.Fatal(err)
			}
			if !r.Shallow {
				t.Fatal("shallow fixture not detected")
			}
			for _, name := range []string{"README.md", "dir/中文 '\n $ [x].bin", "link", "image.png"} {
				got, err := r.WorkingFileContext(ctx, name, MaxBlob)
				want, e := helper.WorkingFileContext(context.Background(), name, MaxBlob)
				if err != nil || e != nil || !bytes.Equal(got, want) {
					t.Fatalf("%q differs: %v/%v %q/%q", name, err, e, got, want)
				}
				size, err := r.BlobSize(ctx, "WORKTREE", name)
				if err != nil || size != int64(len(got)) {
					t.Fatal("wrong size", name, size, err)
				}
				if len(got) > 0 {
					if _, err := r.WorkingFileContext(ctx, name, len(got)-1); !errors.Is(err, ErrLimit) {
						t.Fatal("limit bypass", name, err)
					}
				}
			}
			for _, name := range []string{"outside-link/secret", "fifo", "dir"} {
				if _, err := r.WorkingFileContext(ctx, name, 100); err == nil {
					t.Fatal("invalid type/path accepted", name)
				}
			}
			if _, err := r.WorkingFileContext(ctx, "missing", 100); !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			if _, err := r.WorkingFileContext(ctx, "denied.txt", 100); !errors.Is(err, os.ErrPermission) {
				t.Fatal("permission classification", err)
			}
			root, err := r.fileRoot(ctx, worktreeRoot)
			if err != nil {
				t.Fatal(err)
			}
			child, err := root.submodulePath(ctx, "child")
			if err != nil || child != path.Join(r.Path, "child") {
				t.Fatal("submodule", child, err)
			}
			if _, err := root.submodulePath(ctx, "dir"); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("uninitialized child", err)
			}
			expected := map[string]string{"sftp": "sftp", "tools": "ssh-tools"}[variant]
			if info := b.Info(); info.Backend != "ssh-native" || info.Files.Backend != expected {
				t.Fatal(info)
			}
			if variant == "sftp" && b.Info().Files.FallbackReason != "" {
				t.Fatal("file errors caused fallback", b.Info())
			}
			t.Log("files/links/image/shallow/submodule match helper; denied/missing/limits preserve backend:", b.Info().Files)
		})
	}
}
func TestRealNativeSFTPCancelOwnerAndPeer(t *testing.T) {
	host, location := nativeLiveFixture(t)
	for _, mode := range []string{"cancel", "owner"} {
		t.Run(mode, func(t *testing.T) {
			transport, err := NewSSHTransport()
			if err != nil {
				t.Fatal(err)
			}
			defer transport.Close()
			cfg, err := transport.Bind(SSHConfig{Host: host, Adapter: "ssh-native", Python: "/never/python"})
			if err != nil {
				t.Fatal(err)
			}
			f := newNativeFiles(cfg)
			root := repositoryRoot{path: location}
			ctx, cancel := context.WithCancel(WithExecutor(context.Background(), Executor{SSH: cfg}))
			defer cancel()
			done := make(chan error, 1)
			go func() { _, err := f.Read(ctx, root, "large.bin", MaxOutput); done <- err }()
			deadline := time.Now().Add(5 * time.Second)
			for f.Info().Backend != "sftp" && time.Now().Before(deadline) {
				time.Sleep(10 * time.Millisecond)
			}
			if f.Info().Backend != "sftp" {
				t.Fatal("SFTP handshake not ready")
			}
			peer := newNativeFiles(cfg)
			peerCtx, peerCancel := context.WithTimeout(WithExecutor(context.Background(), Executor{SSH: cfg}), 5*time.Second)
			defer peerCancel()
			if _, err := peer.Read(peerCtx, root, "README.md", 1000); err != nil {
				t.Fatal("peer blocked", err)
			}
			switch mode {
			case "cancel":
				cancel()
			case "owner":
				transport.Close()
			}
			select {
			case err := <-done:
				if !errors.Is(err, context.Canceled) {
					t.Fatal("cancel classification", err)
				}
			case <-time.After(4 * time.Second):
				t.Fatal("SFTP channel did not close")
			}
			if mode == "cancel" {
				if _, err := peer.Read(peerCtx, root, "README.md", 1000); err != nil {
					t.Fatal("unrelated channel broken", err)
				}
			}
			if f.Info().Backend != "sftp" {
				t.Fatal("cancel caused fallback", f.Info())
			}
			t.Log("owned large read canceled; peer isolation / owner close verified")
		})
	}
}

func TestRealNativeSFTPReconnectOwnedMaster(t *testing.T) {
	host, location := nativeLiveFixture(t)
	owner, e := NewSSHTransport()
	if e != nil {
		t.Fatal(e)
	}
	defer owner.Close()
	cfg, e := owner.Bind(SSHConfig{Host: host, Adapter: "ssh-native"})
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, e := Open(WithSSH(ctx, cfg), cfg.Location(location))
	if e != nil {
		t.Fatal(e)
	}
	ctx = r.Context(ctx)
	before, e := r.WorkingFileContext(ctx, "README.md", MaxBlob)
	if e != nil {
		t.Fatal(e)
	}
	if cfg.control == "" {
		t.Skip("no owned Unix control master")
	}
	// This socket was created by this test's transport, never ~/.ssh's master.
	cmd := exec.CommandContext(ctx, "ssh", "-T", "-S", cfg.control, "-O", "exit", "--", host)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatal("owned master close", e, string(out))
	}
	after, e := r.WorkingFileContext(ctx, "README.md", MaxBlob)
	if e != nil || !bytes.Equal(before, after) {
		t.Fatal("new channel did not reconnect", e)
	}
	t.Log("owned ControlMaster stopped; same binding reconnected and returned identical bytes")
}
