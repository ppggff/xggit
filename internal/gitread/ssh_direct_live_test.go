package gitread

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRealDirectSSHReadParityAndTiming(t *testing.T) {
	host, repo := os.Getenv("XGGIT_SSH_TEST_HOST"), os.Getenv("XGGIT_SSH_TEST_REPO")
	if host == "" || repo == "" {
		t.Skip("opt-in real SSH")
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
	helper := NewBinding(Executor{SSH: cfg})
	cfg.Python = "/must/not/run/python"
	direct, err := newDirectSSHBinding(Executor{SSH: cfg})
	if err != nil {
		t.Fatal(err)
	}
	ctx := WithBinding(context.Background(), direct)
	r, err := Open(ctx, cfg.Location(repo))
	if err != nil {
		t.Fatal(err)
	}
	h, err := Open(WithBinding(context.Background(), helper), cfg.Location(repo))
	if err != nil {
		t.Fatal(err)
	}
	before := map[string][]byte{}
	for _, name := range []string{"HEAD", "config", "index"} {
		raw, err := h.remoteFS(context.Background(), "read", h.Common, name, MaxBlob)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		before[name] = raw
	}
	defer func() {
		for name, want := range before {
			raw, err := h.remoteFS(context.Background(), "read", h.Common, name, MaxBlob)
			if err != nil || !bytes.Equal(raw, want) {
				t.Errorf("metadata changed %s: %v", name, err)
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
	if err != nil || len(commits) == 0 {
		t.Fatal(err)
	}
	expected, err := h.History(context.Background(), Query{Tips: []string{h.Head}, Limit: 20})
	if err != nil || !reflect.DeepEqual(commits, expected) {
		t.Fatal("stream history mismatch", err)
	}
	head := commits[0]
	old := r.EmptyTree
	if len(head.Parents) > 0 {
		old = head.Parents[0]
	}
	comparison := Comparison{Old: old, New: head.OID}
	files, err := r.Changes(context.Background(), comparison)
	if err != nil {
		t.Fatal(err)
	}
	var file File
	for _, f := range files {
		if f.Status != "D" && f.Mode != "160000" {
			file = f
			break
		}
	}
	if file.Path == "" {
		t.Fatal("fixture needs a changed text file")
	}
	for _, full := range []bool{false, true} {
		got, err := r.PatchContext(context.Background(), comparison, file, full)
		want, e := h.PatchContext(context.Background(), comparison, file, full)
		if err != nil || e != nil || !bytes.Equal(got, want) {
			t.Fatal("patch mismatch", full, err, e)
		}
	}
	got, err := r.Blob(context.Background(), head.OID, file.Path, MaxBlob)
	want, e := h.Blob(context.Background(), head.OID, file.Path, MaxBlob)
	if err != nil || e != nil || !bytes.Equal(got, want) {
		t.Fatal("blob mismatch", err, e)
	}
	blame, err := r.Blame(context.Background(), head.OID, file.Path)
	expectedBlame, e := h.Blame(context.Background(), head.OID, file.Path)
	if err != nil || e != nil || !reflect.DeepEqual(blame, expectedBlame) {
		t.Fatal("blame mismatch", err, e)
	}
	// Same ten serial Git calls for both adapters. No batching/cache or UI timing.
	queries := [][]string{
		{"ls-tree", "-z", head.OID, "--", file.Path},
		{"cat-file", "-s", head.OID + ":" + file.Path},
		{"cat-file", "-s", head.OID + ":" + file.Path},
		{"cat-file", "-s", old + ":" + file.Path},
		{"diff", "--no-ext-diff", "--no-textconv", "--unified=2147483647", old, head.OID, "--", file.Path},
		{"diff", "--no-ext-diff", "--no-textconv", "--unified=3", old, head.OID, "--", file.Path},
		{"cat-file", "-s", head.OID + ":" + file.Path},
		{"cat-file", "blob", head.OID + ":" + file.Path},
		{"check-attr", "-z", "diff", "--", file.Path},
		{"config", "--null", "--get-regexp", `^diff\.`},
	}
	type sample struct {
		Adapter      string  `json:"adapter"`
		Milliseconds float64 `json:"milliseconds"`
		Calls        int     `json:"calls"`
	}
	samples := []sample{}
	for round := 0; round < 3; round++ {
		outputs := map[string][]byte{}
		for _, variant := range []struct {
			name string
			b    *Binding
		}{{"helper", helper}, {"direct", direct}} {
			start := time.Now()
			for i, args := range queries {
				result := variant.b.runner.Run(WithBinding(context.Background(), variant.b), gitQuery{Dir: r.Path, Args: args, Operation: args[0], Limit: MaxOutput, AcceptExitOne: true})
				if result.Err != nil {
					t.Fatal(variant.name, args, result.Err)
				}
				key := string(rune(i))
				digest := sha256.Sum256(result.Output)
				if variant.name == "helper" {
					outputs[key] = digest[:]
				} else if !bytes.Equal(outputs[key], digest[:]) {
					t.Fatal("ten-call output mismatch", args)
				}
			}
			samples = append(samples, sample{variant.name, float64(time.Since(start)) / float64(time.Millisecond), len(queries)})
		}
	}
	report := struct {
		Host, Repository, Commit, File string
		Refs, Worktrees, History       int
		Samples                        []sample
	}{host, r.Path, head.OID, file.Path, len(refs), len(worktrees), len(commits), samples}
	if name := os.Getenv("XGGIT_DIRECT_REPORT"); name != "" {
		raw, _ := json.MarshalIndent(report, "", "  ")
		if err := os.WriteFile(name, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("direct parity: %d refs / %d worktrees / %d commits; ten-call timings: %+v", len(refs), len(worktrees), len(commits), samples)
}

func TestRealDirectSSHCancelSharedChannelAndRecovery(t *testing.T) {
	host, program := os.Getenv("XGGIT_SSH_TEST_HOST"), os.Getenv("XGGIT_DIRECT_CONTROL_GIT")
	if host == "" || program == "" {
		t.Skip("owned direct control fixture required")
	}
	for _, mode := range []string{"cancel", "deadline", "owner", "parser", "input-cancel"} {
		t.Run(mode, func(t *testing.T) {
			transport, err := NewSSHTransport()
			if err != nil {
				t.Fatal(err)
			}
			defer transport.Close()
			cfg, err := transport.Bind(SSHConfig{Host: host, Git: program, Python: "/must/not/run/python"})
			if err != nil {
				t.Fatal(err)
			}
			b, err := newDirectSSHBinding(Executor{SSH: cfg})
			if err != nil {
				t.Fatal(err)
			}
			budget := 15 * time.Second
			if mode == "deadline" {
				budget = 2 * time.Second
			}
			ctx, cancel := context.WithTimeout(WithBinding(context.Background(), b), budget)
			defer cancel()
			ready := make(chan []string, 1)
			done := make(chan gitResult, 1)
			parserErr := errors.New("parse interrupted")
			q := gitQuery{Dir: "/", Args: []string{"sleep"}, Operation: "direct-control"}
			if mode == "input-cancel" {
				q.Input = bytes.NewReader(bytes.Repeat([]byte("buffered finite input\x00"), 100000))
			}
			go func() {
				done <- b.runner.Stream(ctx, q, func(reader io.Reader) error {
					r := bufio.NewReader(reader)
					line, err := r.ReadString('\n')
					if err != nil {
						return err
					}
					ready <- strings.Fields(line)
					if mode == "parser" {
						return parserErr
					}
					_, err = io.Copy(io.Discard, r)
					return err
				})
			}()
			var pids []string
			select {
			case pids = <-ready:
			case result := <-done:
				t.Fatal("no process IDs", result.Err)
			case <-time.After(10 * time.Second):
				t.Fatal("control did not start")
			}
			if len(pids) != 2 {
				t.Fatal(pids)
			}
			// Independent normal Git channel, sharing this exact control socket.
			cfg.Git = ""
			peer, _ := newDirectSSHBinding(Executor{SSH: cfg})
			if result := peer.runner.Run(WithBinding(context.Background(), peer), gitQuery{Probe: true, Limit: 4096, Operation: "peer-probe"}); result.Err != nil {
				t.Fatal("peer blocked by active request", result.Err)
			}
			if cfg.control == "" {
				t.Fatal("control socket not configured")
			}
			info, err := os.Stat(cfg.control)
			if err != nil || info.Mode()&os.ModeSocket == 0 {
				t.Fatal("shared master socket not present", err)
			}
			start := time.Now()
			switch mode {
			case "cancel", "input-cancel":
				cancel()
			case "owner":
				transport.Close()
			}
			var result gitResult
			select {
			case result = <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("local runner did not return")
			}
			want := error(context.Canceled)
			if mode == "deadline" {
				want = context.DeadlineExceeded
			}
			if mode == "parser" {
				want = parserErr
			}
			if !errors.Is(result.Err, want) {
				t.Fatal("classification", mode, result.Err)
			}
			// Fresh transport: inspect only the two controlled invocation PIDs, never kill
			// from the test. A successful probe alone is not proof of remote cleanup.
			checkCfg := SSHConfig{Host: host, Git: program, Python: "/must/not/run/python"}
			check, _ := newDirectSSHBinding(Executor{SSH: checkCfg})
			checkCtx, checkCancel := context.WithTimeout(WithBinding(context.Background(), check), 5*time.Second)
			defer checkCancel()
			for {
				inspect := check.runner.Run(checkCtx, gitQuery{Dir: "/", Args: append([]string{"inspect"}, pids...), Operation: "inspect-owned", Limit: 4096})
				if inspect.Err != nil {
					t.Fatal(inspect.Err)
				}
				if !strings.Contains(string(inspect.Output), ":alive") {
					break
				}
				select {
				case <-checkCtx.Done():
					t.Fatal("remote process survived", string(inspect.Output))
				case <-time.After(30 * time.Millisecond):
				}
			}
			if mode != "owner" {
				if result := peer.runner.Run(WithBinding(context.Background(), peer), gitQuery{Probe: true, Limit: 4096, Operation: "peer-after-cancel"}); result.Err != nil {
					t.Fatal("unrelated channel broken", result.Err)
				}
			}
			t.Log("direct", mode, "joined and both remote PIDs gone in", time.Since(start))
		})
	}
}

func TestRealDirectSSHPartialInputTimeoutAndTemporaryCleanup(t *testing.T) {
	host := os.Getenv("XGGIT_SSH_TEST_HOST")
	if host == "" {
		t.Skip("opt-in real SSH")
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
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// Observability only: exact production script with its owned temp/reader IDs
	// emitted to stderr. The unfinished wire keeps SSH stdin open after one byte.
	script := strings.Replace(directGitScript, "inputpid=$!", "inputpid=$!\nprintf 'owned-input:%s\\nowned-reader:%s\\n' \"$tmp\" \"$inputpid\" >&2", 1)
	remote := "/usr/bin/env -i PATH=\"$PATH\" /bin/bash --noprofile --norc -c " + shellQuote(script) + " xggit-direct .250 /bin/cat"
	cmd := sshRemoteCommand(ctx, cfg, remote)
	cmd.sshContext = nil
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	cmd.Stdin = reader
	cmd.Stdout = io.Discard
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	writer.Write([]byte("5\na"))
	err = cmd.Wait()
	if code, ok := exitStatus(err); !ok || code != 124 || time.Since(start) > 4*time.Second {
		t.Fatal("remote partial input timer", err, time.Since(start), stderr.String())
	}
	temporary, pid := "", ""
	for _, line := range strings.Split(stderr.String(), "\n") {
		if strings.HasPrefix(line, "owned-input:") {
			temporary = strings.TrimPrefix(line, "owned-input:")
		}
		if strings.HasPrefix(line, "owned-reader:") {
			pid = strings.TrimPrefix(line, "owned-reader:")
		}
	}
	if !strings.HasPrefix(temporary, "/tmp/xggit-direct-input.") || pid == "" || strings.Trim(pid, "0123456789") != "" {
		t.Fatal("missing owned resources", stderr.String())
	}
	check := "[ ! -e " + shellQuote(temporary) + " ] && ! /bin/kill -0 " + shellQuote(pid) + " 2>/dev/null"
	inspect := sshRemoteCommand(ctx, cfg, check)
	inspect.sshContext = nil
	inspect.Stdin = strings.NewReader("")
	if raw, err := inspect.Output(); err != nil {
		t.Fatal("remote input reader/temp survived", err, string(raw))
	}
	t.Log("partial input timed out; owned input reader and temporary directory are gone")
}
