package gitread

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func directFixtureBinding(t *testing.T) *Binding {
	t.Helper()
	cfg := fakeSSH(t, "direct-fixture")
	// A real SSH client and its remote shell are different processes. Keep the
	// mock client separate too, so killing it cannot SIGKILL the remote supervisor.
	if err := os.WriteFile(cfg.client, []byte("#!/bin/sh\nfor last do :; done\nexec 3<&0\n/bin/sh -c \"$last\" <&3 &\nwait \"$!\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	cfg.Python = "/must/not/run/python"
	b, err := newDirectSSHBinding(Executor{SSH: cfg})
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestDirectSSHGitSemanticsAndNoHelperFallback(t *testing.T) {
	dir, g := fixture(t)
	name := "file ' $ [x];$(bad).txt"
	write(t, dir, name, "one\n")
	g("add", ".")
	g("commit", "-m", "First")
	write(t, dir, name, "two\n")
	g("commit", "-am", "Second")
	b := directFixtureBinding(t)
	ctx := WithBinding(context.Background(), b)
	r, err := Open(ctx, b.executor.SSH.Location(dir))
	if err != nil {
		t.Fatal(err)
	}
	if r.ProviderInfo().Backend != "ssh-direct-prototype" || BindingFromContext(r.Context(context.Background())) != b {
		t.Fatal("prototype binding fell back to helper")
	}
	refs, err := r.Refs(context.Background())
	if err != nil || len(refs) == 0 {
		t.Fatal(err)
	}
	index, err := r.HistoryIndex(context.Background(), Query{Tips: []string{r.Head}})
	if err != nil {
		t.Fatal(err)
	}
	commits, _, err := index.Read(context.Background(), 0, 10)
	if err != nil || len(commits) != 2 {
		t.Fatal(err, commits)
	}
	q := gitQuery{Dir: dir, Args: []string{"show", r.Head + ":" + name}, Operation: "show", Limit: 100}
	got := b.runner.Run(ctx, q)
	if got.Err != nil || string(got.Output) != "two\n" {
		t.Fatal(got)
	}
	for _, cap := range []CapabilityID{CapWorkingTree, CapSubmodule, CapRestrictedFiles} {
		if r.Capability(cap).Available || !errors.Is(r.Require(cap), ErrUnsupported) {
			t.Fatal("prototype overclaimed capability", cap)
		}
	}
	root := boundRoot{repositoryRoot: repositoryRoot{path: r.Common, purpose: commonRoot}, binding: b}
	if _, err := root.read(context.Background(), "shallow", 100); !errors.Is(err, ErrUnsupported) {
		t.Fatal("metadata silently used Python", err)
	}
	helper := NewBinding(Executor{SSH: fakeSSH(t, "direct-fixture")})
	for _, args := range [][]string{{"log", "--format=%H%x00%P%x00%B", "--all"}, {"diff", "--no-ext-diff", "--no-textconv", "HEAD^", "HEAD", "--", name}, {"ls-tree", "-rz", "HEAD"}, {"config", "--get", "xggit.absent"}} {
		q := gitQuery{Dir: dir, Args: args, Operation: args[0], Limit: MaxOutput, AcceptExitOne: true}
		a, z := b.runner.Run(ctx, q), helper.runner.Run(WithBinding(context.Background(), helper), q)
		if a.Err != nil || z.Err != nil || !bytes.Equal(a.Output, z.Output) || a.ExitCode != z.ExitCode {
			t.Fatal("helper/direct mismatch", args, a, z)
		}
	}
}
func TestDirectSSHBinaryInputQuotingLimitsAndExitCodes(t *testing.T) {
	dir, _ := fixture(t)
	b := directFixtureBinding(t)
	ctx := WithBinding(context.Background(), b)
	data := bytes.Repeat([]byte("NUL\x00invalid\xff'\n$()"), 10000)
	q := gitQuery{Dir: dir, Args: []string{"hash-object", "--stdin"}, Input: bytes.NewReader(data), Limit: 100, Operation: "hash-object"}
	got := b.runner.Run(ctx, q)
	cmd := exec.Command("git", "-C", dir, "hash-object", "--stdin")
	cmd.Stdin = bytes.NewReader(data)
	want, err := cmd.Output()
	if got.Err != nil || err != nil || !bytes.Equal(got.Output, want) {
		t.Fatal(got, err)
	}
	q.Input = bytes.NewReader(data)
	q.Limit = 1
	if result := b.runner.Run(ctx, q); !errors.Is(result.Err, ErrLimit) {
		t.Fatal("output budget", result)
	}
	q = gitQuery{Dir: dir, Args: []string{"config", "--get", "xggit.absent"}, Limit: 100, Operation: "config"}
	got = b.runner.Run(ctx, q)
	if !isExitStatus(got.Err, 1) || got.ExitCode != 1 {
		t.Fatal(got)
	}
	q.AcceptExitOne = true
	if got = b.runner.Run(ctx, q); got.Err != nil || got.ExitCode != 1 {
		t.Fatal(got)
	}
	q = gitQuery{Dir: dir, Args: []string{"hash-object", "--stdin"}, Input: io.MultiReader(strings.NewReader(strings.Repeat("x", MaxOutput)), strings.NewReader("x")), Limit: 100, Operation: "hash-object"}
	if got = b.runner.Run(ctx, q); !errors.Is(got.Err, ErrLimit) {
		t.Fatal("input budget", got)
	}
	// Shell quoting carries arbitrary bytes directly, without helper JSON coercion.
	raw := string([]byte{'x', 0xff, '\'', '$', '(', ')'})
	program := filepath.Join(t.TempDir(), "argv fixture")
	os.WriteFile(program, []byte("#!/bin/sh\nfor last do :; done\nprintf '%s' \"$last\"\n"), 0700)
	cfg := b.executor.SSH
	cfg.Git = program
	b, _ = newDirectSSHBinding(Executor{SSH: cfg})
	q = gitQuery{Dir: dir, Args: []string{raw}, Limit: 100, Operation: "byte-argv"}
	got = b.runner.Run(WithBinding(context.Background(), b), q)
	if got.Err != nil || !bytes.Equal(got.Output, []byte(raw)) {
		t.Fatal("argv bytes changed", got)
	}
	q.Args = []string{"bad\x00arg"}
	if got = b.runner.Run(WithBinding(context.Background(), b), q); got.Err == nil {
		t.Fatal("NUL accepted")
	}
}

// Controlled program remains in its own group and exposes only its own PIDs.
const directControlProgram = `#!/bin/bash
for arg do :; done
if [ "$arg" = input ] ; then cat >/dev/null; fi
if [ "$arg" = stderr ]; then head -c 70000 /dev/zero >&2; exit; fi
sleep 30 &
child=$!
printf '%s %s\n' "$$" "$child"
wait "$child"
`

func TestDirectSSHCancelDeadlineParserAndConnectionOwner(t *testing.T) {
	for _, mode := range []string{"cancel", "deadline", "owner", "parser", "input-cancel"} {
		t.Run(mode, func(t *testing.T) {
			b := directFixtureBinding(t)
			program := filepath.Join(t.TempDir(), "owned control")
			os.WriteFile(program, []byte(directControlProgram), 0700)
			cfg := b.executor.SSH
			cfg.Git = program
			transport, err := NewSSHTransport()
			if err != nil {
				t.Fatal(err)
			}
			defer transport.Close()
			cfg, err = transport.Bind(cfg)
			if err != nil {
				t.Fatal(err)
			}
			b, _ = newDirectSSHBinding(Executor{SSH: cfg})
			budget := 10 * time.Second
			if mode == "deadline" {
				budget = time.Second
			}
			ctx, cancel := context.WithTimeout(WithBinding(context.Background(), b), budget)
			defer cancel()
			ready := make(chan []string, 1)
			done := make(chan gitResult, 1)
			parserErr := errors.New("parser stopped")
			q := gitQuery{Dir: "/", Args: []string{"sleep"}, Operation: "direct-control"}
			if mode == "input-cancel" {
				q.Input = bytes.NewReader(bytes.Repeat([]byte("input"), 5000))
				q.Args = []string{"input"}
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
				t.Fatal("not ready", result)
			case <-time.After(5 * time.Second):
				t.Fatal("control timeout")
			}
			if len(pids) != 2 {
				t.Fatal(pids)
			}
			switch mode {
			case "cancel", "input-cancel":
				cancel()
			case "owner":
				transport.Close()
			}
			var result gitResult
			select {
			case result = <-done:
			case <-time.After(4 * time.Second):
				t.Fatal("cancel failed")
			}
			want := error(context.Canceled)
			if mode == "deadline" {
				want = context.DeadlineExceeded
			}
			if mode == "parser" {
				want = parserErr
			}
			if !errors.Is(result.Err, want) {
				t.Fatal(mode, result.Err)
			}
			// Observe only controlled PIDs. Avoid ps, which is blocked in this sandbox.
			deadline := time.Now().Add(2 * time.Second)
			for _, text := range pids {
				pid, err := strconv.Atoi(text)
				if err != nil {
					t.Fatal(err)
				}
				process, _ := os.FindProcess(pid)
				for process.Signal(syscall.Signal(0)) == nil && time.Now().Before(deadline) {
					time.Sleep(10 * time.Millisecond)
				}
				if err := process.Signal(syscall.Signal(0)); err == nil {
					details, _ := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "pid=,ppid=,pgid=,stat=,command=").CombinedOutput()
					t.Fatal("owned process survived", pid, string(details))
				} else if errors.Is(err, os.ErrPermission) {
					t.Skip("sandbox prevents owned PID observation")
				}
			}
		})
	}
}
func TestDirectPrototypeDoesNotChangeDefaultProfile(t *testing.T) {
	e := Executor{SSH: fakeSSH(t, "default-stays-helper")}
	b, err := newDirectSSHBinding(e)
	if err != nil {
		t.Fatal(err)
	}
	normal := NewBinding(e)
	if normal.Info().Backend != "ssh-helper" || reflect.TypeOf(normal.files) != reflect.TypeOf(helperFiles{}) || b.Info().Backend != "ssh-direct-prototype" {
		t.Fatal("default strategy changed")
	}
}

func TestDirectSSHRemoteWatchdogDuringPartialInput(t *testing.T) {
	b := directFixtureBinding(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	remote := "/usr/bin/env -i PATH=\"$PATH\" /bin/bash --noprofile --norc -c " + shellQuote(directGitScript) + " xggit-direct .200 /bin/cat"
	cmd := sshRemoteCommand(ctx, b.executor.SSH, remote)
	cmd.sshContext = nil // exact wire bytes, intentionally incomplete
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	cmd.Stdin = reader
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	writer.Write([]byte("5\na"))
	err = cmd.Wait()
	if code, ok := exitStatus(err); !ok || code != 124 || time.Since(start) > time.Second {
		t.Fatal("remote input timer did not stop pending input", err, time.Since(start))
	}
}
func TestDirectSSHHomeIncludesAndXDGAttributesMatchHelper(t *testing.T) {
	dir, g := fixture(t)
	home := t.TempDir()
	xdg := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", xdg)
	os.WriteFile(filepath.Join(home, "git-extra"), []byte("[xggit]\ninclude-value = expanded\n"), 0600)
	os.MkdirAll(filepath.Join(xdg, "git"), 0700)
	os.WriteFile(filepath.Join(xdg, "git/attributes"), []byte("*.txt diff=python\n"), 0600)
	g("config", "include.path", "~/git-extra")
	direct := directFixtureBinding(t)
	cfg := fakeSSH(t, "direct-fixture")
	helper := NewBinding(Executor{SSH: cfg})
	for _, args := range [][]string{{"config", "--includes", "--get", "xggit.include-value"}, {"check-attr", "diff", "--", "file.txt"}} {
		q := gitQuery{Dir: dir, Args: args, Operation: args[0], Limit: 4096}
		a, z := direct.runner.Run(WithBinding(context.Background(), direct), q), helper.runner.Run(WithBinding(context.Background(), helper), q)
		if a.Err != nil || z.Err != nil || !bytes.Equal(a.Output, z.Output) {
			t.Fatal("home/config environment differs", args, a, z)
		}
	}
}

func TestDirectSSHStderrBudgets(t *testing.T) {
	b := directFixtureBinding(t)
	program := filepath.Join(t.TempDir(), "stderr control")
	os.WriteFile(program, []byte(directControlProgram), 0700)
	cfg := b.executor.SSH
	cfg.Git = program
	b, _ = newDirectSSHBinding(Executor{SSH: cfg})
	ctx := WithBinding(context.Background(), b)
	for _, stream := range []bool{false, true} {
		q := gitQuery{Dir: "/", Args: []string{"stderr"}, Operation: "stderr-limit", Limit: 100, Timeout: 3 * time.Second}
		var result gitResult
		if stream {
			result = b.runner.Stream(ctx, q, func(r io.Reader) error { _, err := io.Copy(io.Discard, r); return err })
		} else {
			result = b.runner.Run(ctx, q)
		}
		if !errors.Is(result.Err, ErrLimit) {
			t.Fatal("stderr budget", stream, result.Err)
		}
	}
}

func TestDirectSSHStderrHasNoShellJobNotices(t *testing.T) {
	b := directFixtureBinding(t)
	program := filepath.Join(t.TempDir(), "error control")
	if err := os.WriteFile(program, []byte("#!/bin/sh\nprintf 'exact Git stderr\\n' >&2\nexit 7\n"), 0700); err != nil {
		t.Fatal(err)
	}
	cfg := b.executor.SSH
	cfg.Git = program
	b, _ = newDirectSSHBinding(Executor{SSH: cfg})
	ctx := WithBinding(context.Background(), b)
	for i := 0; i < 6; i++ {
		q := gitQuery{Dir: "/", Args: []string{"version"}, Operation: "stderr-parity", Limit: 100}
		var result gitResult
		if i%2 == 0 {
			result = b.runner.Run(ctx, q)
		} else {
			result = b.runner.Stream(ctx, q, func(r io.Reader) error { _, err := io.Copy(io.Discard, r); return err })
		}
		if result.ExitCode != 7 || string(result.Stderr) != "exact Git stderr\n" {
			t.Fatal("shell notices polluted Git stderr", result)
		}
	}
}

func TestDirectSupervisorStderrIsolation(t *testing.T) {
	b := directFixtureBinding(t)
	ctx := t.Context()
	// Insert a deterministic shell diagnostic at the boundary before Git starts.
	launch, ok := strings.CutPrefix(directGitScript, directProcessInput)
	if !ok {
		t.Fatal("missing direct supervisor setup")
	}
	script := directProcessInput + "printf 'supervisor diagnostic\n' >&2\n" + launch
	for _, code := range []string{"0", "7"} {
		t.Run(code, func(t *testing.T) {
			cmd := sshDirectScriptCommand(ctx, b.executor.SSH, script, []string{"/bin/sh", "-c", `printf 'result'; printf 'xggit-direct: child setpgid\000\377' >&2; exit "$1"`, "child", code})
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			stdout, err := cmd.Output()
			if code == "0" && err != nil {
				t.Fatal(err)
			}
			if code == "7" {
				if exit, ok := exitStatus(err); !ok || exit != 7 {
					t.Fatal("lost child exit code", err)
				}
			}
			if string(stdout) != "result" || stderr.String() != "xggit-direct: child setpgid\x00\xff" {
				t.Fatalf("stdout=%q stderr=%q", stdout, stderr.Bytes())
			}
		})
	}
}

func TestDirectSupervisorReportsInvalidInput(t *testing.T) {
	for _, tc := range []struct{ input, want string }{{"bad\n", "invalid input length"}, {"33554433\n", "input limit"}} {
		cmd := exec.CommandContext(t.Context(), "/bin/bash", "--noprofile", "--norc", "-c", directGitScript, "xggit-direct", "5", "/bin/false")
		cmd.Stdin = strings.NewReader(tc.input)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if code, ok := exitStatus(err); !ok || code != 125 || len(out) != 0 || stderr.String() != "xggit-direct: "+tc.want+"\n" {
			t.Fatalf("input=%q stdout=%q stderr=%q error=%v", tc.input, out, stderr.Bytes(), err)
		}
	}
}
