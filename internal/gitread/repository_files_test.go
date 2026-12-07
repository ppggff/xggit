package gitread

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fileBackends(t *testing.T, dir string, check func(*testing.T, *Repo, context.Context)) {
	t.Helper()
	for _, backend := range []string{"local", "helper", "native-sftp", "native-tools"} {
		t.Run(backend, func(t *testing.T) {
			r := &Repo{Path: dir, Common: filepath.Join(dir, ".git")}
			if backend == "helper" {
				r.Endpoint = fakeSSH(t, "files-host")
			} else if strings.HasPrefix(backend, "native-") {
				r.Endpoint = nativeFixtureConfig(t, strings.TrimPrefix(backend, "native-"))
				r.binding = NewBinding(Executor{SSH: r.Endpoint})
			}
			check(t, r, r.Context(context.Background()))
		})
	}
}

func TestRepositoryFilesLocalHelperParityAndLimits(t *testing.T) {
	dir, _ := fixture(t)
	name := "dir/中文 ' $ [test]\\.bin"
	if err := os.MkdirAll(filepath.Join(dir, "dir"), 0700); err != nil {
		t.Fatal(err)
	}
	data := []byte("before\x00\xff\nafter")
	write(t, dir, name, string(data))
	outside := t.TempDir()
	write(t, outside, "secret", "outside secret")
	if err := os.Symlink(outside, filepath.Join(dir, "outside")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "dir"), filepath.Join(dir, "inside")); err != nil {
		t.Fatal(err)
	}
	fileBackends(t, dir, func(t *testing.T, r *Repo, ctx context.Context) {
		got, err := r.WorkingFileContext(ctx, name, len(data))
		if err != nil || !bytes.Equal(got, data) {
			t.Fatal("working bytes changed", err, got)
		}
		n, err := r.BlobSize(ctx, "WORKTREE", name)
		if err != nil || n != int64(len(data)) {
			t.Fatal("stat changed", n, err)
		}
		if _, err := r.WorkingFileContext(ctx, name, len(data)-1); !errors.Is(err, ErrLimit) {
			t.Fatal("missing read limit", err)
		}
		link, err := r.WorkingFileContext(ctx, "outside", len(outside))
		if err != nil || string(link) != outside {
			t.Fatal("link target was followed instead of text", err)
		}
		n, err = r.BlobSize(ctx, "WORKTREE", "outside")
		if err != nil || n != int64(len(outside)) {
			t.Fatal("link size", n, err)
		}
		if _, err := r.WorkingFileContext(ctx, "outside", 1); !errors.Is(err, ErrLimit) {
			t.Fatal("link text bypassed read limit", err)
		}
		for _, bad := range []string{"outside/secret", "inside/" + filepath.Base(name), "dir", "dir//file", "dir/../file", "./file", "../secret", "/secret", "", "dir/\x00bad"} {
			if _, err := r.WorkingFileContext(ctx, bad, 4096); err == nil {
				t.Fatal("unsafe/invalid working path accepted", bad)
			}
			if _, err := r.BlobSize(ctx, "WORKTREE", bad); err == nil {
				t.Fatal("unsafe/invalid size path accepted", bad)
			}
		}
		if _, err := r.WorkingFileContext(ctx, "missing", 4096); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("missing file changed", err)
		}
		canceled, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := r.WorkingFileContext(canceled, name, 4096); !errors.Is(err, context.Canceled) {
			t.Fatal("cancel swallowed", err)
		}
	})
}

func TestRepositoryMetadataRootsConfineAndRejectSymlinks(t *testing.T) {
	dir, _ := fixture(t)
	outside := filepath.Join(t.TempDir(), "shallow")
	content := strings.Repeat("a", 40) + "\n"
	if err := os.WriteFile(outside, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	fileBackends(t, dir, func(t *testing.T, r *Repo, ctx context.Context) {
		root, err := r.fileRoot(ctx, commonRoot)
		if err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"config", "../config", "objects/x", "./shallow", "/shallow"} {
			if _, err := root.read(ctx, bad, 4096); err == nil {
				t.Fatal("unapproved metadata exposed", bad)
			}
		}
		name := filepath.Join(dir, ".git", "shallow")
		if err := os.Symlink(outside, name); err != nil {
			t.Fatal(err)
		}
		if _, err := root.read(ctx, "shallow", 4096); err == nil {
			t.Fatal("metadata symlink read")
		}
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := root.read(ctx, "shallow", 4096)
		if err != nil || string(got) != content {
			t.Fatal("regular metadata unreadable", err)
		}
		if _, err := root.read(ctx, "shallow", 1); !errors.Is(err, ErrLimit) {
			t.Fatal("metadata read limit", err)
		}
		if err := os.Remove(name); err != nil {
			t.Fatal(err)
		}
	})
}

type observingFiles struct {
	binding  *Binding
	purposes *[]rootPurpose
}

func (fs observingFiles) check(ctx context.Context, root repositoryRoot) {
	if BindingFromContext(ctx) != fs.binding {
		panic("root routed to a different binding")
	}
	*fs.purposes = append(*fs.purposes, root.purpose)
}
func (fs observingFiles) Read(ctx context.Context, root repositoryRoot, name string, limit int) ([]byte, error) {
	fs.check(ctx, root)
	return []byte("root-bound"), nil
}
func (fs observingFiles) Size(ctx context.Context, root repositoryRoot, name string) (int64, error) {
	fs.check(ctx, root)
	return 10, nil
}
func (fs observingFiles) SubmodulePath(ctx context.Context, root repositoryRoot, name string) (string, error) {
	fs.check(ctx, root)
	return "/remote/repo/child", nil
}

func TestRepositoryRootsKeepBindingAndSeparatePurposes(t *testing.T) {
	b := NewBinding(Executor{SSH: SSHConfig{Host: "host-a"}})
	var purposes []rootPurpose
	b.files = observingFiles{b, &purposes}
	r := &Repo{Endpoint: SSHConfig{Host: "host-a"}, Path: "/remote/repo", Common: "/remote/common"}
	ctx := WithBinding(context.Background(), b)
	work, err := r.fileRoot(ctx, worktreeRoot)
	if err != nil {
		t.Fatal(err)
	}
	common, err := r.fileRoot(ctx, commonRoot)
	if err != nil {
		t.Fatal(err)
	}
	other := WithExecutor(context.Background(), Executor{SSH: SSHConfig{Host: "host-b"}})
	if got, err := work.read(other, "file", 4096); err != nil || string(got) != "root-bound" {
		t.Fatal(got, err)
	}
	if _, err := work.size(other, "file"); err != nil {
		t.Fatal(err)
	}
	if _, err := work.submodulePath(other, "child"); err != nil {
		t.Fatal(err)
	}
	if _, err := common.read(other, "shallow", 4096); err != nil {
		t.Fatal(err)
	}
	if len(purposes) != 4 || purposes[3] != commonRoot {
		t.Fatal("root purposes merged", purposes)
	}
	before := len(purposes)
	if _, err := common.read(other, "config", 4096); err == nil || len(purposes) != before {
		t.Fatal("invalid request reached executor")
	}
	if _, err := common.submodulePath(other, "shallow"); err == nil {
		t.Fatal("metadata root accepted worktree operation")
	}
	if _, err := common.size(other, "shallow"); err == nil {
		t.Fatal("metadata root accepted workspace stat")
	}
}

func TestTargetPathRulesAndProviderCapabilities(t *testing.T) {
	remote := targetPaths{remote: true}
	if value, err := remote.absolute("/remote/a/../repo"); err != nil || value != "/remote/repo" {
		t.Fatal(value, err)
	}
	if _, err := remote.absolute("C:\\remote\\repo"); err == nil {
		t.Fatal("target used host path rules")
	}
	if err := validPath("file\\with-backslash"); err != nil {
		t.Fatal("Git path confused with host separators", err)
	}
	r := &Repo{Path: "/remote/repo", Common: "/remote/common", Endpoint: SSHConfig{Host: "host-a"}, Bare: true}
	info := r.ProviderInfo()
	if info.Kind != "git-cli" || info.Backend != "ssh-helper" || info.Identity != r.Identity() || info.Verified {
		t.Fatal(info)
	}
	if !r.Capability(CapBlob).Available || r.Capability(CapWorkingTree).Available {
		t.Fatal("bare capability semantics")
	}
	if err := r.Require("unknown"); !errors.Is(err, ErrUnsupported) {
		t.Fatal("missing capability not explicit", err)
	}
	if _, err := r.WorkingFileContext(context.Background(), "file", 100); !errors.Is(err, ErrUnsupported) {
		t.Fatal("bare file access bypassed capability", err)
	}
	if _, err := r.BlobSize(context.Background(), "WORKTREE", "file"); !errors.Is(err, ErrUnsupported) {
		t.Fatal("bare stat bypassed capability", err)
	}
}

func TestRepositoryEndpointRuntimeLivesInBinding(t *testing.T) {
	dir, g := fixture(t)
	write(t, dir, "file", "content")
	g("add", ".")
	g("commit", "-m", "file")
	factory := NewBindingFactory(nil)
	defer factory.Close()
	b, err := factory.Bind(Executor{SSH: fakeSSH(t, "root-lifetime")})
	if err != nil {
		t.Fatal(err)
	}
	r, err := Open(WithBinding(context.Background(), b), b.executor.SSH.Location(dir))
	if err != nil {
		t.Fatal(err)
	}
	if r.Endpoint.transport != nil || r.Endpoint.control != "" || r.binding == nil {
		t.Fatal("runtime resources retained in repository endpoint")
	}
	if got, err := r.WorkingFileContext(context.Background(), "file", 100); err != nil || string(got) != "content" {
		t.Fatal("repository fallback lost binding", err)
	}
	factory.Close()
	if _, err := r.WorkingFileContext(context.Background(), "file", 100); !errors.Is(err, context.Canceled) {
		t.Fatal("closed repository owner fell back to an unbound connection", err)
	}
}

func TestHelperRejectsLossyPathEncodingBeforeExecution(t *testing.T) {
	dir, _ := fixture(t)
	r := &Repo{Path: dir, Endpoint: fakeSSH(t, "encoding-host")}
	name := "bad\xff.txt"
	write(t, dir, "bad\ufffd.txt", "wrong file")
	if _, err := r.WorkingFileContext(context.Background(), name, 100); !errors.Is(err, ErrUnsupported) {
		t.Fatal("lossy UTF-8 replacement could read a different file", err)
	}
	if _, err := r.Blob(context.Background(), strings.Repeat("a", 40), name, 100); !errors.Is(err, ErrUnsupported) {
		t.Fatal("lossy Git argv accepted", err)
	}
	t.Run("local-byte-name", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("raw POSIX name"), 0600); err != nil {
			t.Skip("filesystem does not accept this byte name")
		}
		local := &Repo{Path: dir}
		if got, err := local.WorkingFileContext(context.Background(), name, 100); err != nil || string(got) != "raw POSIX name" {
			t.Fatal("POSIX byte name regressed", err)
		}
	})
}

func TestHistoryIndexFallbackKeepsEffectiveProfileAndOwner(t *testing.T) {
	dir, g := fixture(t)
	g("commit", "--allow-empty", "-m", "history")
	head := g("rev-parse", "HEAD")
	old := fakeSSH(t, "history-config-owner")
	old.Git = filepath.Join(t.TempDir(), "missing-old-git")
	current := old
	program, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	current.Git, err = filepath.Abs(program)
	if err != nil {
		t.Fatal(err)
	}
	factory := NewBindingFactory(nil)
	defer factory.Close()
	b, err := factory.Bind(Executor{SSH: current})
	if err != nil {
		t.Fatal(err)
	}
	r := &Repo{Endpoint: old, Path: dir, Common: filepath.Join(dir, ".git")}
	index, err := r.HistoryIndex(WithBinding(context.Background(), b), Query{Tips: []string{head}})
	if err != nil {
		t.Fatal(err)
	}
	commits, _, err := index.Read(context.Background(), 0, 10)
	if err != nil || len(commits) != 1 || commits[0].OID != head {
		t.Fatal("index fell back to old metadata profile", err)
	}
	if index.endpoint.transport != nil || index.endpoint.control != "" || index.endpoint.Git != current.Git {
		t.Fatal("index configuration/runtime not separated")
	}
	factory.Close()
	if _, _, err := index.Read(context.Background(), 0, 10); !errors.Is(err, context.Canceled) {
		t.Fatal("index lost captured connection owner", err)
	}
}
