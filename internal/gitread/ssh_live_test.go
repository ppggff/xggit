package gitread

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"time"
)

// Exercises the semantic Stream runner, in addition to the protocol-level test
// below. The controlled program lives in the user-authorized disposable fixture.
func TestRealSSHRunnerCancelRecovery(t *testing.T) {
	host, program := os.Getenv("XGGIT_SSH_TEST_HOST"), os.Getenv("XGGIT_SSH_TEST_CONTROL_GIT")
	if host == "" || program == "" {
		t.Skip("controlled remote fixture not configured")
	}
	for _, mode := range []string{"cancel", "deadline", "close"} {
		t.Run(mode, func(t *testing.T) {
			factory := NewBindingFactory(nil)
			defer factory.Close()
			b, err := factory.Bind(Executor{SSH: SSHConfig{Host: host, Git: program}})
			if err != nil {
				t.Fatal(err)
			}
			budget := 30 * time.Second
			if mode == "deadline" {
				budget = 3 * time.Second
			}
			ctx, cancel := context.WithTimeout(WithBinding(context.Background(), b), budget)
			defer cancel()
			pids := make(chan []string, 1)
			done := make(chan gitResult, 1)
			go func() {
				done <- b.runner.Stream(ctx, gitQuery{Dir: "/", Args: []string{"sleep"}, Operation: "runner-cancel"}, func(r io.Reader) error {
					reader := bufio.NewReader(r)
					line, err := reader.ReadString('\n')
					if err != nil {
						return err
					}
					pids <- strings.Fields(line)
					_, err = io.Copy(io.Discard, reader)
					return err
				})
			}()
			var ids []string
			select {
			case ids = <-pids:
			case result := <-done:
				t.Fatal("runner stopped before process IDs", result.Err)
			case <-time.After(10 * time.Second):
				t.Fatal("controlled process did not start")
			}
			if len(ids) != 2 {
				t.Fatal("invalid controlled process IDs", ids)
			}
			start := time.Now()
			switch mode {
			case "cancel":
				cancel()
			case "close":
				factory.Close()
			}
			var result gitResult
			select {
			case result = <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("runner did not join canceled process")
			}
			want := error(context.Canceled)
			if mode == "deadline" {
				want = context.DeadlineExceeded
			}
			if !errors.Is(result.Err, want) {
				t.Fatal("runner cancellation classification", result.Err)
			}
			elapsed := time.Since(start)
			// Only inspect PIDs supplied by this controlled invocation. The helper
			// owns cancellation/reaping; never send signals from the test itself.
			checkCtx, checkCancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer checkCancel()
			for {
				cmd := sshCommand(checkCtx, SSHConfig{Host: host, Git: program}, remoteRequest{Op: "git", Args: append([]string{"inspect"}, ids...)})
				raw, err := cmd.Output()
				if err != nil {
					t.Fatal("verify controlled processes", err)
				}
				if !strings.Contains(string(raw), ":alive") {
					break
				}
				select {
				case <-checkCtx.Done():
					t.Fatal("remote processes survived cancellation", string(raw))
				case <-time.After(50 * time.Millisecond):
				}
			}
			if _, err := ProbeSSH(context.Background(), SSHConfig{Host: host}); err != nil {
				t.Fatal("fresh independent connection failed", err)
			}
			t.Log("runner", mode, "joined in", elapsed, "and both remote processes gone")
		})
	}
}

// Requires an explicitly provisioned disposable helper, never an ordinary repo.
func TestRealSSHCancelProcessRecovery(t *testing.T) {
	host, program := os.Getenv("XGGIT_SSH_TEST_HOST"), os.Getenv("XGGIT_SSH_TEST_CONTROL_GIT")
	if host == "" || program == "" {
		t.Skip("controlled remote fixture not configured")
	}
	for _, mode := range []string{"cancel", "input-cancel", "deadline", "close"} {
		t.Run(mode, func(t *testing.T) {
			transport, err := NewSSHTransport()
			if err != nil {
				t.Fatal(err)
			}
			defer transport.Close()
			cfg, err := transport.Bind(SSHConfig{Host: host, Git: program})
			if err != nil {
				t.Fatal(err)
			}
			budget := 30 * time.Second
			if mode == "deadline" {
				budget = 3 * time.Second
			}
			ctx, cancel := context.WithTimeout(context.Background(), budget)
			defer cancel()
			cmd := sshCommand(ctx, cfg, remoteRequest{Op: "git", Args: []string{"sleep"}})
			if mode == "input-cancel" {
				cmd = sshCommand(ctx, cfg, remoteRequest{Op: "git", Args: []string{"backpressure"}})
				cmd.Stdin = strings.NewReader(strings.Repeat("input", 1<<20))
			}
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err = cmd.Start(); err != nil {
				t.Fatal(err)
			}
			reader := bufio.NewScanner(stdout)
			if !reader.Scan() {
				_ = cmd.Wait()
				t.Fatal("no remote process IDs", reader.Err())
			}
			pids := strings.Fields(reader.Text())
			if mode == "input-cancel" {
				if len(pids) != 3 || pids[2] == "0" {
					cancel()
					_ = cmd.Wait()
					t.Fatal("input backpressure not observed", pids)
				}
				t.Log("remote unread stdin bytes", pids[2])
				pids = pids[:2]
			}
			if len(pids) != 2 {
				t.Fatal(pids)
			}
			start := time.Now()
			switch mode {
			case "cancel", "input-cancel":
				cancel()
			case "close":
				transport.Close()
			}
			if err = cmd.Wait(); err == nil {
				t.Fatal("slow process unexpectedly completed")
			}
			if time.Since(start) > 4*time.Second {
				t.Fatal("cancellation was not bounded")
			}
			// Independent owner after Close; never closes the user's SSH master.
			check := SSHConfig{Host: host, Git: program}
			deadline := time.Now().Add(5 * time.Second)
			for {
				verify := sshCommand(context.Background(), check, remoteRequest{Op: "git", Args: append([]string{"inspect"}, pids...)})
				var stderr bytes.Buffer
				verify.Stderr = &stderr
				out, e := verify.Output()
				if e != nil {
					t.Fatal(e, stderr.String())
				}
				if !strings.Contains(string(out), ":alive") {
					t.Log(mode, "remote process group reclaimed", time.Since(start))
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("remote processes survived %s: %s", mode, out)
				}
				time.Sleep(100 * time.Millisecond)
			}
			if _, err = ProbeSSH(context.Background(), SSHConfig{Host: host}); err != nil {
				t.Fatal("reconnect", err)
			}
		})
	}
}

// Opt-in read-only acceptance. Never creates or changes a remote repository.
func TestRealSSHReadOnlySmoke(t *testing.T) {
	host := os.Getenv("XGGIT_SSH_TEST_HOST")
	if host == "" {
		t.Skip("explicit real SSH target not configured")
	}
	cfg := SSHConfig{Host: host, Git: os.Getenv("XGGIT_SSH_TEST_GIT"), Python: os.Getenv("XGGIT_SSH_TEST_PYTHON")}
	transport, err := NewSSHTransport()
	if err != nil {
		t.Fatal(err)
	}
	defer transport.Close()
	cfg, err = transport.Bind(cfg)
	if err != nil {
		t.Fatal(err)
	}
	info, err := ProbeSSH(WithSSH(context.Background(), cfg), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("Remote runtime", host, info.GitVersion)
	repo := os.Getenv("XGGIT_SSH_TEST_REPO")
	if repo == "" {
		return
	}
	r, err := Open(WithSSH(context.Background(), cfg), cfg.Location(repo))
	if err != nil {
		t.Fatal(err)
	}
	if info := r.ProviderInfo(); info.Kind != "git-cli" || info.Backend != "ssh-helper" || !info.Verified {
		t.Fatal("provider descriptor", info)
	}
	if r.Endpoint.transport != nil || r.Endpoint.control != "" || r.binding == nil {
		t.Fatal("repository endpoint retained transport resources")
	}
	common, err := r.fileRoot(context.Background(), commonRoot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = common.read(context.Background(), "shallow", MaxOutput); err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal("restricted metadata adapter", err)
	}
	if _, err = common.read(context.Background(), "config", 4096); err == nil {
		t.Fatal("metadata allowlist bypassed")
	}
	metadata := map[string][]byte{}
	for _, name := range []string{"HEAD", "config", "index"} {
		raw, err := r.remoteFS(context.Background(), "read", r.Common, name, MaxBlob)
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, ErrLimit) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		metadata[name] = raw
	}
	defer func() {
		for name, before := range metadata {
			after, err := r.remoteFS(context.Background(), "read", r.Common, name, MaxBlob)
			if err != nil || !bytes.Equal(before, after) {
				t.Errorf("remote metadata changed during read: %s: %v", name, err)
			}
		}
	}()
	refs, err := r.Refs(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	worktrees, err := r.Worktrees(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	index, err := r.HistoryIndex(context.Background(), Query{Tips: []string{r.Head}})
	if err != nil {
		t.Fatal(err)
	}
	commits, _, err := index.Read(context.Background(), 0, 20)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("Remote repo", r.Location(), "refs", len(refs), "worktrees", len(worktrees), "history", index.Len())
	if len(commits) == 0 {
		return
	}
	commit := commits[0]
	old := r.EmptyTree
	if len(commit.Parents) > 0 {
		old = commit.Parents[0]
	}
	files, err := r.Changes(context.Background(), Comparison{Old: old, New: commit.OID})
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if file.Status == "D" || file.Mode == "160000" {
			continue
		}
		blob, err := r.Blob(context.Background(), commit.OID, file.Path, MaxBlob)
		if err != nil {
			t.Fatal(err)
		}
		patch, err := r.PatchContext(context.Background(), Comparison{Old: old, New: commit.OID}, file, true)
		if err != nil {
			t.Fatal(err)
		}
		_, err = r.Blame(context.Background(), commit.OID, file.Path)
		if err != nil {
			t.Fatal(err)
		}
		if !r.Bare {
			working, readErr := r.Blob(context.Background(), "WORKTREE", file.Path, MaxBlob)
			if readErr != nil && !errors.Is(readErr, os.ErrNotExist) {
				t.Fatal(readErr)
			}
			if readErr == nil {
				size, sizeErr := r.BlobSize(context.Background(), "WORKTREE", file.Path)
				if sizeErr != nil || size != int64(len(working)) {
					t.Fatal("restricted worktree size/content", size, sizeErr)
				}
			}
			if _, err = r.WorkingFileContext(context.Background(), "../escape", 4096); err == nil {
				t.Fatal("restricted root accepted traversal")
			}
		}
		t.Log("Remote file", file.Path, "bytes", len(blob), "patch bytes", len(patch))
		break
	}
}

func TestRealSSHScaleFixture(t *testing.T) {
	host, path := os.Getenv("XGGIT_SSH_TEST_HOST"), os.Getenv("XGGIT_SSH_TEST_SCALE_REPO")
	if host == "" || path == "" {
		t.Skip("explicit large fixture not configured")
	}
	transport, err := NewSSHTransport()
	if err != nil {
		t.Fatal(err)
	}
	defer transport.Close()
	cfg, err := transport.Bind(SSHConfig{Host: host})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	r, err := Open(WithSSH(context.Background(), cfg), cfg.Location(path))
	if err != nil {
		t.Fatal(err)
	}
	t.Log("open", time.Since(start))
	start = time.Now()
	index, err := r.HistoryIndex(context.Background(), Query{Tips: []string{r.Head}})
	if err != nil || index.Len() != 12000 {
		t.Fatal(index, err)
	}
	t.Log("index 12000", time.Since(start))
	start = time.Now()
	first, more, err := index.Read(context.Background(), 0, 200)
	if err != nil || len(first) != 200 || !more {
		t.Fatal(len(first), more, err)
	}
	t.Log("first 200", time.Since(start))
	start = time.Now()
	next, more, err := index.Read(context.Background(), 200, 200)
	if err != nil || len(next) != 200 || !more || first[199].OID == next[0].OID {
		t.Fatal("continuation", err)
	}
	t.Log("next 200", time.Since(start))
	start = time.Now()
	all, more, err := index.Read(context.Background(), 0, 0)
	if err != nil || len(all) != 12000 || more {
		t.Fatal("full history", len(all), err)
	}
	t.Log("full 12000", time.Since(start))
	start = time.Now()
	found, err := r.History(context.Background(), Query{Tips: []string{r.Head}, Kind: "message", Text: "scale commit 11999", Limit: 200})
	if err != nil || len(found) != 1 {
		t.Fatal("search", len(found), err)
	}
	t.Log("message search", time.Since(start))
	start = time.Now()
	tree, err := r.Tree(context.Background(), r.Head)
	if err != nil || len(tree) != 1002 {
		t.Fatal("tree", len(tree), err)
	}
	t.Log("tree 1002", time.Since(start))
	size, err := r.BlobSize(context.Background(), r.Head, "large.bin")
	if err != nil || size != 13<<20 {
		t.Fatal(size, err)
	}
	if _, err = r.Blob(context.Background(), r.Head, "large.bin", MaxBlob); !errors.Is(err, ErrLimit) {
		t.Fatal("large file budget", err)
	}
	start = time.Now()
	matches, err := r.Grep(context.Background(), r.Head, "fixture content")
	if err != nil || len(matches) != 1000 {
		t.Fatal("code search", len(matches), err)
	}
	t.Log("code search 1000", time.Since(start))
}
