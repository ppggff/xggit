package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"xggit/internal/diagnostic"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
)

type worktreeTiming struct {
	Phase    string        `json:"phase"`
	Path     string        `json:"path"`
	ReadMS   float64       `json:"readMs"`
	Bytes    int           `json:"bytes"`
	Size     int64         `json:"size"`
	Deferred bool          `json:"deferred"`
	Hash     string        `json:"hash"`
	Error    string        `json:"error,omitempty"`
	Calls    []sshDiffCall `json:"calls"`
}

// Opt-in against the explicitly owned disposable fixture. Exercises the same
// readFileLimit/presentation preparation used by the App, without a GUI window.
func TestRealSSHWorktreeFilePerformance(t *testing.T) {
	receipt := os.Getenv("XGGIT_NATIVE_FIXTURE")
	if receipt == "" {
		t.Skip("set XGGIT_NATIVE_FIXTURE")
	}
	data, e := os.ReadFile(receipt)
	if e != nil {
		t.Fatal(e)
	}
	var fixture struct{ Host, Repo, Binary string }
	if e = json.Unmarshal(data, &fixture); e != nil {
		t.Fatal(e)
	}
	oldStore := diagnostic.Default
	diagnostic.Default = diagnostic.New()
	defer func() { diagnostic.Default = oldStore }()
	cfgLog := diagnostic.Defaults()
	cfgLog.Save = false
	diagnostic.Default.Configure(cfgLog)
	owner, e := gitread.NewSSHTransport()
	if e != nil {
		t.Fatal(e)
	}
	defer owner.Close()
	cfg, e := owner.Bind(gitread.SSHConfig{Host: fixture.Host, Adapter: "ssh-native"})
	if e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
	defer cancel()
	r, e := gitread.Open(gitread.WithSSH(ctx, cfg), cfg.Location(fixture.Repo))
	if e != nil {
		t.Fatal(e)
	}
	ctx = r.Context(ctx)
	meta := *r
	meta.Path = r.Common
	meta.Bare = false
	metadata := map[string]string{}
	for _, name := range []string{"HEAD", "config", "index", "shallow"} {
		b, e := meta.WorkingFileContext(ctx, name, gitread.MaxBlob)
		if e != nil {
			t.Fatal(name, e)
		}
		metadata[name] = fmt.Sprintf("%x", sha256.Sum256(b))
	}
	a := &App{prefs: defaults()}
	defer a.fileCache.Close()
	var samples []worktreeTiming
	measure := func(phase, name, scope, status string, mode, limit int) {
		t.Helper()
		clearDiagnosticStoreFixture(t)
		p := newPage(r, "workspace timing", "working")
		f := gitread.File{Path: name, Status: status}
		start := time.Now()
		apply, err := readFileLimit(ctx, r, gitread.Comparison{Scope: scope}, mode, 0, scope, f, limit, a)
		sample := worktreeTiming{Phase: phase, Path: name, ReadMS: float64(time.Since(start).Microseconds()) / 1000}
		for _, v := range diagnostic.Default.Snapshot() {
			sample.Calls = append(sample.Calls, sshDiffCall{v.Operation, float64(v.Duration.Microseconds()) / 1000, v.Result})
		}
		if err != nil {
			sample.Error = err.Error()
			t.Errorf("%s: %v", phase, err)
		} else {
			setFileIdentity(p, f)
			a.installFileContent(p, apply)
			sample.Bytes = len(p.fileBody.Text())
			sample.Size = p.fileBody.Size()
			sample.Deferred = p.fileBody.Large()
			sample.Hash = fmt.Sprintf("%x", sha256.Sum256(p.fileBody.Raw()))
			if phase == "large-deferred" && !p.fileBody.Large() {
				t.Error("large file wasn't deferred")
			}
			if phase == "large-explicit" && len(p.fileBody.Text()) != 16<<20 {
				sample.Error = p.info.Notice()
				t.Error("large explicit payload", len(p.fileBody.Text()))
			}
			if name == "README.md" && len(p.fileBody.Text()) == 0 {
				t.Error("working text missing")
			}
			if name == "preview.png" && !p.hasImage() {
				t.Error("image preview missing")
			}
		}
		samples = append(samples, sample)
		t.Logf("%s path=%q ms=%.2f calls=%d bytes=%d deferred=%v error=%s", phase, name, sample.ReadMS, len(sample.Calls), sample.Bytes, sample.Deferred, sample.Error)
	}
	measure("first-readme", "README.md", "unstaged", "M", 0, gitread.MaxBlob)
	for i := range 3 {
		measure(fmt.Sprintf("image-%d", i), "preview.png", "untracked", "?", 0, gitread.MaxBlob)
		measure(fmt.Sprintf("binary-%d", i), fixture.Binary, "unstaged", "M", 1, gitread.MaxBlob)
		measure(fmt.Sprintf("return-readme-%d", i), "README.md", "unstaged", "M", 0, gitread.MaxBlob)
	}
	measure("large-deferred", "large.bin", "untracked", "?", 0, gitread.MaxBlob)
	measure("large-explicit", "large.bin", "untracked", "?", 0, gitread.MaxOutput)
	unchanged := true
	for name, want := range metadata {
		b, e := meta.WorkingFileContext(ctx, name, gitread.MaxBlob)
		if e != nil || fmt.Sprintf("%x", sha256.Sum256(b)) != want {
			unchanged = false
			t.Errorf("metadata changed: %s %v", name, e)
		}
	}
	if a.fileCache.Usage().Entries != 0 {
		t.Error("working payload cached")
	}
	report := struct {
		Host, Repository  string
		Samples           []worktreeTiming
		MetadataUnchanged bool
		Cache             filecontent.Usage
	}{fixture.Host, fixture.Repo, samples, unchanged, a.fileCache.Usage()}
	if path := os.Getenv("XGGIT_SSH_WORKTREE_REPORT"); path != "" {
		b, e := json.MarshalIndent(report, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(path, b, 0600); e != nil {
			t.Fatal(e)
		}
	}
}
