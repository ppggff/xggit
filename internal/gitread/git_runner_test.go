package gitread

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type fakeGitRunner struct {
	run    func(context.Context, gitQuery) gitResult
	stream func(context.Context, gitQuery, func(io.Reader) error) gitResult
}

func (r fakeGitRunner) Run(ctx context.Context, q gitQuery) gitResult { return r.run(ctx, q) }
func (r fakeGitRunner) Stream(ctx context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
	return r.stream(ctx, q, parse)
}

func TestOnlyLocalLogStreamsRequestBufferedOutput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "git")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf '%s' \"${GIT_FLUSH-unset}\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_FLUSH", "1")
	r := processGitRunner{executor: Executor{Executable: path}}
	for _, op := range []string{"log", "show"} {
		q := gitQuery{Dir: dir, Args: []string{op}, Operation: op, Limit: 64}
		var output bytes.Buffer
		result := r.Stream(context.Background(), q, func(reader io.Reader) error {
			_, err := output.ReadFrom(reader)
			return err
		})
		want := "unset"
		if op == "log" {
			want = "0"
		}
		if result.Err != nil || output.String() != want {
			t.Fatal("stream", op, output.String(), result.Err)
		}
		if got := r.Run(context.Background(), q); got.Err != nil || string(got.Output) != "unset" {
			t.Fatal("non-stream", op, string(got.Output), got.Err)
		}
	}
	if os.Getenv("GIT_FLUSH") != "1" {
		t.Fatal("runner changed process environment")
	}
}

func TestRunnerSemanticSeamWithoutProcess(t *testing.T) {
	b := NewBinding(Executor{Executable: "/unavailable/git"})
	queries := []gitQuery{}
	oid := strings.Repeat("a", 40)
	b.runner = fakeGitRunner{
		run: func(ctx context.Context, q gitQuery) gitResult {
			queries = append(queries, q)
			if q.Probe {
				return gitResult{Output: []byte("git version fake\n"), ExitCode: 0}
			}
			if q.AcceptExitOne {
				return gitResult{ExitCode: 1}
			}
			return gitResult{Output: []byte(oid + "\n"), ExitCode: 0}
		},
		stream: func(ctx context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
			queries = append(queries, q)
			return gitResult{ExitCode: 0, Err: parse(strings.NewReader("stream\x00\xff"))}
		},
	}
	ctx := WithBinding(context.Background(), b)
	r := &Repo{Path: "/absent/repo"}
	if got, err := r.Resolve(ctx, "HEAD"); err != nil || got != oid {
		t.Fatal(got, err)
	}
	if _, err := runOptionalGit(ctx, r.Path, 100, "config", "--get", "absent"); err != nil {
		t.Fatal(err)
	}
	if info, err := probeGit(ctx, r.Path); err != nil || info.GitVersion != "git version fake" {
		t.Fatal(info, err)
	}
	var output []byte
	if err := streamHistoryCommand(ctx, r.Path, []string{"log"}, nil, func(r io.Reader) error { var err error; output, err = io.ReadAll(r); return err }); err != nil || !bytes.Equal(output, []byte("stream\x00\xff")) {
		t.Fatal(err, output)
	}
	if len(queries) != 4 || queries[0].Args[0] != "rev-parse" || !queries[1].AcceptExitOne || !queries[2].Probe {
		t.Fatal("semantic operations bypassed binding", queries)
	}
	if BindingFromContext(r.Context(ctx)) != b {
		t.Fatal("Repo.Context replaced captured runner")
	}
}

func TestRunnerNeutralExitStatusLimitsAndStreamError(t *testing.T) {
	dir, _ := fixture(t)
	for _, cfg := range []Executor{{}, {SSH: fakeSSH(t, "runner-helper")}} {
		ctx := WithExecutor(context.Background(), cfg)
		q := gitQuery{Dir: dir, Args: []string{"config", "--get", "xggit.absent"}, Operation: "config", Limit: 1024}
		result := runQuery(ctx, q)
		var concrete *exec.ExitError
		if result.Err == nil || result.ExitCode != 1 || !isExitStatus(result.Err, 1) || errors.As(result.Err, &concrete) {
			t.Fatal("runner leaked process-specific exit/error", result)
		}
		q.AcceptExitOne = true
		result = runQuery(ctx, q)
		if result.Err != nil || result.ExitCode != 1 {
			t.Fatal("optional exit status lost", result)
		}
		data := []byte("NUL\x00non-utf8\xff\n")
		q = gitQuery{Dir: dir, Args: []string{"hash-object", "--stdin"}, Operation: "hash-object", Input: bytes.NewReader(data), Limit: 100}
		result = runQuery(ctx, q)
		expected := exec.Command("git", "-C", dir, "hash-object", "--stdin")
		expected.Stdin = bytes.NewReader(data)
		want, err := expected.Output()
		if result.Err != nil || result.ExitCode != 0 || err != nil || !bytes.Equal(result.Output, want) {
			t.Fatal("input bytes changed", result, err)
		}
		q.Input = bytes.NewReader(data)
		q.Limit = 1
		if result := runQuery(ctx, q); !errors.Is(result.Err, ErrLimit) {
			t.Fatal("output limit", result)
		}
		parserErr := errors.New("rejected by parser")
		if err := streamHistoryCommand(ctx, dir, []string{"--version"}, nil, func(r io.Reader) error { _, _ = io.ReadAll(r); return parserErr }); !errors.Is(err, parserErr) {
			t.Fatal("parser error hidden by deliberate cancellation", err)
		}
	}
}

func TestRunnerStderrBudgetAndParentDeadline(t *testing.T) {
	for _, stream := range []bool{false, true} {
		program := filepath.Join(t.TempDir(), "stderr-writer")
		script := "#!/bin/sh\nprintf '" + strings.Repeat("x", (64<<10)+1) + "' >&2\n"
		if err := os.WriteFile(program, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
		ctx := WithExecutor(context.Background(), Executor{Executable: program})
		q := gitQuery{Args: []string{"--version"}, Operation: "version", Limit: 100}
		var result gitResult
		if stream {
			result = BindingFromContext(ctx).runner.Stream(ctx, q, func(r io.Reader) error { _, err := io.Copy(io.Discard, r); return err })
		} else {
			result = runQuery(ctx, q)
		}
		if !errors.Is(result.Err, ErrLimit) {
			t.Fatal("stderr cap swallowed", stream, result.Err)
		}
		if err := os.WriteFile(program, []byte("#!/bin/sh\nexec /bin/sleep 10\n"), 0700); err != nil {
			t.Fatal(err)
		}
		limited, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
		start := time.Now()
		if stream {
			result = BindingFromContext(limited).runner.Stream(limited, q, func(r io.Reader) error { _, err := io.Copy(io.Discard, r); return err })
		} else {
			result = runQuery(limited, q)
		}
		cancel()
		if !errors.Is(result.Err, context.DeadlineExceeded) || time.Since(start) > time.Second {
			t.Fatal("deadline masked/unbounded", stream, result.Err, time.Since(start))
		}
	}
}

func TestBindingSnapshotAndRepositoryEndpointSelection(t *testing.T) {
	e := Executor{Executable: "/selected/local/git", SSH: fakeSSH(t, "same-host")}
	e.SSH.Git = "/selected/remote/git"
	b := NewBinding(e)
	ctx := WithBinding(context.Background(), b)
	e.SSH.Git = "/changed/git"
	r := &Repo{Endpoint: e.SSH}
	if got := ExecutorFromContext(r.Context(ctx)); got.SSH.Git != "/selected/remote/git" || BindingFromContext(r.Context(ctx)) != b {
		t.Fatal("old repo metadata replaced task snapshot", got)
	}
	other := &Repo{Endpoint: fakeSSH(t, "other-host")}
	if got := ExecutorFromContext(other.Context(ctx)); got.SSH.Host != "other-host" {
		t.Fatal("wrong endpoint inherited", got)
	}
	if got := ExecutorFromContext((&Repo{}).Context(ctx)); got.SSH.Host != "" {
		t.Fatal("local repo inherited SSH", got)
	}
	sentinel := errors.New("stop before parsing")
	b.runner = fakeGitRunner{stream: func(inherited context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
		if BindingFromContext(inherited) != b {
			t.Fatal("history replaced task binding")
		}
		return gitResult{ExitCode: -1, Err: sentinel}
	}}
	h := HistoryIndex{endpoint: e.SSH, path: "/repo", ids: []string{strings.Repeat("a", 40)}}
	if _, _, err := h.Read(ctx, 0, 1); !errors.Is(err, sentinel) {
		t.Fatal("history index bypassed captured runner", err)
	}
	if same := NewBinding(b.Executor()); same.Info().ConfigurationID != b.Info().ConfigurationID || same.Info().Generation == b.Info().Generation {
		t.Fatal("configuration/runtime identities conflated")
	}
	factory := NewBindingFactory(nil)
	defer factory.Close()
	bound, err := factory.Bind(b.Executor())
	if err != nil || bound.Executor().SSH.transport == nil {
		t.Fatal("factory did not bind transport", err)
	}
	factory.Close()
	if _, err := factory.Bind(b.Executor()); !errors.Is(err, context.Canceled) {
		t.Fatal("closed owner silently fell back", err)
	}
}

// A real canceled open can land at any of these reads depending on which
// process finishes first. In particular a canceled optional config probe
// must not publish a repository with a partial set of capabilities.
func TestOpenCancellationAtMetadataReads(t *testing.T) {
	for _, stage := range []string{"--path-format=absolute", "--show-toplevel", "--verify", "symbolic-ref", "config"} {
		t.Run(stage, func(t *testing.T) {
			dir := t.TempDir()
			b := NewBinding(Executor{})
			ctx, cancel := context.WithCancel(WithBinding(t.Context(), b))
			defer cancel()
			b.runner = fakeGitRunner{run: func(query context.Context, q gitQuery) gitResult {
				if query.Err() != nil {
					t.Fatal("continued after cancellation", q.Args)
				}
				if q.Probe {
					return gitResult{Output: []byte("git version 2.50.0\n")}
				}
				key := q.Operation
				if key == "rev-parse" {
					key = q.Args[1]
				}
				if key == stage {
					cancel()
					return gitResult{Err: query.Err()}
				}
				switch key {
				case "--path-format=absolute":
					return gitResult{Output: []byte("false\nfalse\nsha1\n" + filepath.Join(dir, ".git") + "\n")}
				case "--show-toplevel":
					return gitResult{Output: []byte(dir + "\n")}
				case "--verify":
					return gitResult{Output: []byte(strings.Repeat("a", 40) + "\n")}
				case "symbolic-ref":
					return gitResult{Output: []byte("main\n")}
				}
				t.Fatal("unexpected metadata probe", q.Args)
				return gitResult{}
			}}
			repo, err := Open(ctx, dir)
			if repo != nil || !errors.Is(err, context.Canceled) || ctx.Err() == nil {
				t.Fatalf("canceled open returned %+v, %v", repo, err)
			}
		})
	}
}

// Successful resolution does not guarantee that the subsequent log
// traversal can still read the object. Distinguish a failed read from an
// empty one without racing a real Git process against cancellation.
func TestCommitReportsFailureAfterResolvingRevision(t *testing.T) {
	oid := strings.Repeat("b", 40)
	b := NewBinding(Executor{})
	ctx := WithBinding(t.Context(), b)
	repo := &Repo{Path: "/fixture"}
	for _, failure := range []error{errors.New("interrupted history"), nil} {
		resolved, read := false, false
		b.runner = fakeGitRunner{run: func(_ context.Context, q gitQuery) gitResult {
			switch q.Operation {
			case "rev-parse":
				resolved = true
				return gitResult{Output: []byte(oid + "\n")}
			case "log":
				read = resolved
				return gitResult{Err: failure}
			default:
				t.Fatal("unexpected Git operation", q.Operation)
				return gitResult{}
			}
		}}
		got, err := repo.Commit(ctx, "HEAD")
		if !read || got.OID != "" || err == nil || failure != nil && !errors.Is(err, failure) || failure == nil && err.Error() != "提交不存在" {
			t.Fatal(read, got.OID, err)
		}
	}
}
