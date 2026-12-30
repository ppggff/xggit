package gitread

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/iotest"
	"time"
)

// This fixture exercises the exact SSH command framing/helper, but executes it
// locally. It is not evidence of network authentication or remote-host acceptance.
func fakeSSH(t *testing.T, host string) SSHConfig {
	t.Helper()
	client := filepath.Join(t.TempDir(), "ssh fixture")
	script := "#!/bin/sh\nfor last do :; done\nexec /bin/sh -c \"$last\"\n"
	if err := os.WriteFile(client, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal(err)
	}
	return SSHConfig{Host: host, Git: git, Python: python, client: client}
}
func TestSSHMetadataJoinsReadsAndRetriesOnlyTransportErrors(t *testing.T) {
	cfg := SSHConfig{Host: "metadata.test"}
	b := NewBinding(Executor{SSH: cfg})
	r := &Repo{Endpoint: cfg, Path: "/repo", binding: b}
	for _, failure := range []error{ErrSSH, ErrLimit, context.Canceled} {
		t.Run(failure.Error(), func(t *testing.T) {
			ctx, cancel := context.WithCancel(WithBinding(t.Context(), b))
			defer cancel()
			var started, finished atomic.Int32
			together := make(chan struct{})
			b.runner = fakeGitRunner{run: func(ctx context.Context, q gitQuery) gitResult {
				defer finished.Add(1)
				n := started.Add(1)
				if n == 3 {
					close(together)
				}
				select {
				case <-together:
				case <-time.After(3 * time.Second):
					return gitResult{Err: errors.New("independent metadata reads ran serially")}
				}
				if n <= 3 && q.Operation == "stash" {
					if failure == context.Canceled {
						cancel()
						return gitResult{Err: ErrSSH}
					}
					return gitResult{Err: failure}
				}
				if q.Operation == "worktree" {
					return gitResult{Output: []byte("worktree /repo\x00HEAD abc\x00\x00")}
				}
				return gitResult{}
			}}
			refs, ws, st, err := r.ReadMetadata(ctx)
			if started.Load() != finished.Load() {
				t.Fatal("unjoined reader")
			}
			if failure == ErrSSH {
				if err != nil || len(ws) != 1 || started.Load() != 6 {
					t.Fatal("serial fallback", err, ws, started.Load())
				}
			} else if !errors.Is(err, failure) || refs != nil || ws != nil || st != nil || started.Load() != 3 {
				t.Fatal("partial metadata, lost error or unexpected retry", err, started.Load())
			}
		})
	}
}

func TestSSHLocationValidationAndEndpointIdentity(t *testing.T) {
	cfg := SSHConfig{Host: "host-alias", User: "person", Port: 2222}
	loc := cfg.Location("/repo with 'quotes/#[]")
	got, p, err := ParseLocation(loc)
	if err != nil || got.ID() != cfg.ID() || p != "/repo with 'quotes/#[]" {
		t.Fatal(loc, got, p, err)
	}
	ipv6 := SSHConfig{Host: "2001:db8::1", Port: 2222, User: "person"}
	if saved, p, err := ParseLocation(ipv6.Location("/project")); err != nil || saved != ipv6 || p != "/project" {
		t.Fatal(saved, p, err)
	}
	for _, bad := range []string{"ssh://host:0/repo", "ssh://-bad/repo", "ssh://host/../repo?git=evil", "ssh://user:secret@host/repo", "ssh://host/relative#fragment", "ssh://host", "ssh://host/repo?x=1"} {
		if _, _, err := ParseLocation(bad); err == nil {
			t.Fatal(bad)
		}
	}
	a := &Repo{Path: "/repo", Common: "/repo/.git", Endpoint: cfg}
	b := &Repo{Path: a.Path, Common: a.Common, Endpoint: SSHConfig{Host: "another-host"}}
	if a.Identity() == b.Identity() || a.Identity() == a.Common || a.Location() == a.Path {
		t.Fatal("endpoint collision")
	}
}
func TestSSHHelperReadFlowAndNoLocalFilesystemFallback(t *testing.T) {
	d, g := fixture(t)
	name := "file ' $name.txt"
	write(t, d, name, "one\ntwo\n")
	g("add", ".")
	g("commit", "-m", "first")
	write(t, d, name, "one\nchanged\n")
	g("commit", "-am", "second")
	write(t, d, name, "working\n")
	write(t, d, "untracked.bin", "\x00payload\xff")
	cfg := fakeSSH(t, "fixture-host")
	ctx := WithSSH(context.Background(), cfg)
	r, err := Open(ctx, cfg.Location(d))
	if err != nil {
		t.Fatal(err)
	}
	if r.Endpoint.Host != cfg.Host || r.Path != d && r.Path != "/private"+d {
		t.Fatal(r)
	}
	index, err := r.HistoryIndex(context.Background(), Query{Tips: []string{r.Head}})
	if err != nil {
		t.Fatal(err)
	}
	commits, _, err := index.Read(context.Background(), 0, 10)
	if err != nil || len(commits) != 2 {
		t.Fatal(commits, err)
	}
	files, err := r.Changes(context.Background(), Comparison{Old: commits[1].OID, New: r.Head})
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	patch, err := r.PatchContext(context.Background(), Comparison{Old: commits[1].OID, New: r.Head}, files[0], true)
	if err != nil || !strings.Contains(string(patch), "+changed") {
		t.Fatal(string(patch), err)
	}
	blob, err := r.Blob(context.Background(), "WORKTREE", "untracked.bin", 4096)
	if err != nil || string(blob) != "\x00payload\xff" {
		t.Fatal(blob, err)
	}
	n, err := r.BlobSize(context.Background(), "WORKTREE", name)
	if err != nil || n != 8 {
		t.Fatal(n, err)
	}
	blame, err := r.Blame(context.Background(), r.Head, name)
	if err != nil || len(blame) != 2 {
		t.Fatal(blame, err)
	}
	matches, err := r.Grep(context.Background(), r.Head, "changed")
	if err != nil || len(matches) != 1 {
		t.Fatal(matches, err)
	}
	if _, err = r.ComparisonExport(context.Background(), Comparison{Old: commits[1].OID, New: r.Head}, true); err != nil {
		t.Fatal(err)
	}
	// Remote reads must use the transport even if a matching local file exists.
	broken := *r
	broken.Endpoint.client = filepath.Join(t.TempDir(), "no-ssh")
	if _, err = broken.Blob(context.Background(), "WORKTREE", name, 4096); !errors.Is(err, ErrSSH) {
		t.Fatal("fell back to local file", err)
	}
	outside := t.TempDir()
	write(t, outside, "secret", "outside")
	if err = os.Symlink(outside, filepath.Join(d, "outside")); err != nil {
		t.Fatal(err)
	}
	if _, err = r.Blob(context.Background(), "WORKTREE", "outside/secret", 4096); err == nil {
		t.Fatal("escaped working tree")
	}
	link, err := r.Blob(context.Background(), "WORKTREE", "outside", 4096)
	if err != nil || string(link) != outside {
		t.Fatal(string(link), err)
	}
	if _, err = r.Blob(context.Background(), "WORKTREE", name, 1); !errors.Is(err, ErrLimit) {
		t.Fatal(err)
	}
	if _, err = r.Blob(context.Background(), "WORKTREE", "missing", 4096); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestSSHHelperShallowAndSubmoduleMetadata(t *testing.T) {
	source, g := fixture(t)
	write(t, source, "child.txt", "first\n")
	g("add", ".")
	g("commit", "-m", "first")
	write(t, source, "child.txt", "second\n")
	g("commit", "-am", "second")
	root := t.TempDir()
	clone := filepath.Join(root, "shallow")
	cmd := exec.Command("git", "-c", "core.hooksPath=/dev/null", "clone", "--depth=1", "file://"+source, clone)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	cfg := fakeSSH(t, "fixture-host")
	ctx := WithSSH(context.Background(), cfg)
	shallow, err := Open(ctx, cfg.Location(clone))
	if err != nil || !shallow.Shallow || len(shallow.shallowIDs) != 1 {
		t.Fatal(shallow, err)
	}
	parent, p := fixture(t)
	p("-c", "protocol.file.allow=always", "submodule", "add", source, "child")
	p("commit", "-m", "submodule")
	r, err := Open(ctx, cfg.Location(parent))
	if err != nil {
		t.Fatal(err)
	}
	sub, err := r.Submodule(context.Background(), r.Head, "child")
	if err != nil || !sub.Initialized || !sub.HasRecorded || !strings.HasPrefix(sub.LocalPath, "ssh://fixture-host/") {
		t.Fatal(sub, err)
	}
	child, err := Open(ctx, sub.LocalPath)
	if err != nil || child.Endpoint.Host != cfg.Host || child.Head != sub.LocalHead {
		t.Fatal(child, err)
	}
}

func TestSSHTransportPrivateSocketLifetime(t *testing.T) {
	transport, err := NewSSHTransport()
	if err != nil {
		t.Fatal(err)
	}
	cfg := fakeSSH(t, "host-a")
	bound, err := transport.Bind(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if transport.directory != "" {
		st, err := os.Stat(transport.directory)
		if err != nil || st.Mode().Perm() != 0700 {
			t.Fatal("unsafe socket directory", st, err)
		}
		if len(bound.control) > 100 {
			t.Fatal("Unix socket path too long", bound.control)
		}
		other, _ := transport.Bind(SSHConfig{Host: "host-b", client: cfg.client})
		if other.control == bound.control {
			t.Fatal("control socket endpoint collision")
		}
	}
	directory := transport.directory
	transport.Close()
	if directory != "" {
		if _, err = os.Stat(directory); !os.IsNotExist(err) {
			t.Fatal("socket directory retained", err)
		}
	}
	clean, err := transport.Bind(bound)
	if !errors.Is(err, context.Canceled) || clean.transport == nil {
		t.Fatal("reused stale control socket")
	}
}

func TestSSHTransportCloseCancelsAlreadyConstructedCommand(t *testing.T) {
	transport, err := NewSSHTransport()
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "started")
	client := filepath.Join(t.TempDir(), "client")
	if err = os.WriteFile(client, []byte("#!/bin/sh\nprintf started > "+shellQuote(marker)+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	cfg, err := transport.Bind(SSHConfig{Host: "host-a", client: client})
	if err != nil {
		t.Fatal(err)
	}
	cmd := sshCommand(context.Background(), cfg, remoteRequest{Op: "git", Args: []string{"--version"}})
	transport.Close()
	// Close itself uses a control command; remove that owned fixture's marker.
	_ = os.Remove(marker)
	if err = cmd.Run(); !errors.Is(err, context.Canceled) {
		t.Fatal("constructed command survived shutdown", err)
	}
	if _, err = os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("late client started after shutdown", err)
	}
}

func TestSSHTransportOwnerCancellationIsSynchronous(t *testing.T) {
	transport, err := NewSSHTransport()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := transport.Bind(fakeSSH(t, "host-a"))
	if err != nil {
		t.Fatal(err)
	}
	directory := transport.directory
	defer os.RemoveAll(directory)
	parent, cancel := context.WithCancel(t.Context())
	cancel()
	if err := transport.commandContext(parent).Err(); !errors.Is(err, context.Canceled) {
		t.Fatal("already canceled parent left a command runnable", err)
	}
	// Exercise shutdown without control-command latency hiding an async race.
	transport.directory = ""
	cmd := sshCommand(context.Background(), cfg, remoteRequest{Op: "git", Args: []string{"--version"}})
	transport.Close()
	if err = cmd.Run(); !errors.Is(err, context.Canceled) || cmd.Process != nil {
		t.Fatal("command started after owner cancellation", err)
	}
}

func TestSSHFramedInputPreservesBytesAndLimit(t *testing.T) {
	d, _ := fixture(t)
	cfg := fakeSSH(t, "input-fixture")
	ctx := WithSSH(context.Background(), cfg)
	data := strings.Repeat("binary\x00\xff\n", 256<<10)
	local := command(context.Background(), d, "hash-object", "--stdin")
	local.Stdin = strings.NewReader(data)
	want, err := local.Output()
	if err != nil {
		t.Fatal(err)
	}
	cmd := command(ctx, d, "hash-object", "--stdin")
	cmd.Stdin = strings.NewReader(data)
	got, err := cmd.Output()
	if err != nil || string(got) != string(want) {
		t.Fatal("input framing changed bytes", err)
	}
	boundary := command(ctx, d, "hash-object", "--stdin")
	boundary.Stdin = strings.NewReader(strings.Repeat("x", MaxOutput))
	if _, err = boundary.Output(); err != nil {
		t.Fatal("exact input boundary", err)
	}
	broken := command(ctx, d, "hash-object", "--stdin")
	sentinel := errors.New("input reader failed")
	broken.Stdin = iotest.ErrReader(sentinel)
	if _, err = broken.Output(); !errors.Is(err, sentinel) {
		t.Fatal("input error lost", err)
	}
	limited := command(ctx, d, "hash-object", "--stdin")
	limited.Stdin = strings.NewReader(strings.Repeat("x", MaxOutput+1))
	if _, err = limited.Output(); !errors.Is(err, ErrLimit) {
		t.Fatal("missing input budget", err)
	}
}

func TestSSHStreamInputCaptureJoinsBeforeTrace(t *testing.T) {
	d, g := fixture(t)
	write(t, d, "file", "text\n")
	g("add", ".")
	g("commit", "-m", "fixture")
	detailedConfig(t)
	cfg := fakeSSH(t, "trace-fixture")
	complete := "HEAD\nHEAD\n"
	var body strings.Builder
	if err := streamHistoryCommand(WithSSH(context.Background(), cfg), d, []string{"cat-file", "--batch-check"}, strings.NewReader(complete), func(r io.Reader) error { _, err := io.Copy(&body, r); return err }); err != nil {
		t.Fatal(err)
	}
	captured := Diagnostics()
	detail := captured[len(captured)-1].Detail
	if detail == nil || string(detail.Stdin) != complete || string(detail.Stdout) != body.String() {
		t.Fatal("logical Git streams changed")
	}
	input := strings.Repeat("HEAD\n", 20000)
	err := streamHistoryCommand(WithSSH(context.Background(), cfg), d, []string{"cat-file", "--batch-check"}, strings.NewReader(input), func(r io.Reader) error { var b [1]byte; _, _ = r.Read(b[:]); return errors.New("parser stopped") })
	if err == nil {
		t.Fatal("missing parser rejection")
	}
	entries := Diagnostics()
	v := entries[len(entries)-1].Detail
	if v == nil || !v.Incomplete || !strings.HasPrefix(input, string(v.Stdin)) {
		t.Fatal("invalid input trace")
	}
}

func TestSSHHistoryBatchOrder(t *testing.T) {
	d, g := fixture(t)
	for _, text := range []string{"one", "two", "three"} {
		write(t, d, "file", text)
		g("add", ".")
		g("commit", "-m", text)
	}
	cfg := fakeSSH(t, "batch-fixture")
	ctx := WithSSH(context.Background(), cfg)
	r, err := Open(ctx, cfg.Location(d))
	if err != nil {
		t.Fatal(err)
	}
	h, err := r.HistoryIndex(ctx, Query{Tips: []string{r.Head}})
	if err != nil {
		t.Fatal(err)
	}
	cs, err := readHistoryBatches(ctx, d, h.ids, 2)
	if err != nil || len(cs) != 3 {
		t.Fatal(len(cs), err)
	}
	for i, c := range cs {
		if c.OID != h.ids[i] {
			t.Fatal("batch reordered snapshot")
		}
	}
}
