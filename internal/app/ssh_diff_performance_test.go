package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"xggit/internal/diagnostic"
	"xggit/internal/filecontent"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

type sshDiffCall struct {
	Operation    string  `json:"operation"`
	Milliseconds float64 `json:"ms"`
	Result       string  `json:"result"`
}
type sshDiffSample struct {
	Phase      string  `json:"phase"`
	Path       string  `json:"path"`
	ReadMS     float64 `json:"readMs"`
	ApplyMS    float64 `json:"applyMs"`
	FrameMS    float64 `json:"headlessFirstFrameMs"`
	FrameError string  `json:"headlessFrameError,omitempty"`
	Bytes      int     `json:"selectedBlobBytes"`
	BlobSHA256 string  `json:"blobSHA256"`
	// Independent compact Git reference, fetched after timing/snapshotting.
	// This is not a hash of the loaded full-patch/editor payload.
	DiffSHA256 string            `json:"diffSHA256"`
	Hunks      int               `json:"visibleHunks"`
	Cache      filecontent.Usage `json:"cache"`
	Calls      []sshDiffCall     `json:"calls"`
}

// Explicit opt-in, read-only real SSH measurement. It calls the same file-read
// implementation as loadFile; no production transport/cache behavior is changed.
func TestRealSSHFileDiffPerformance(t *testing.T) {
	host, path := os.Getenv("XGGIT_SSH_DIFF_HOST"), os.Getenv("XGGIT_SSH_DIFF_REPO")
	if host == "" || path == "" {
		t.Skip("set XGGIT_SSH_DIFF_HOST/REPO")
	}
	oldStore := diagnostic.Default
	diagnostic.Default = diagnostic.New()
	defer func() { diagnostic.Default = oldStore }()
	cfgLog := diagnostic.Defaults()
	cfgLog.Save = false
	diagnostic.Default.Configure(cfgLog)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	transport, err := gitread.NewSSHTransport()
	if err != nil {
		t.Fatal(err)
	}
	defer transport.Close()
	adapter := os.Getenv("XGGIT_SSH_DIFF_ADAPTER")
	cfg, err := transport.Bind(gitread.SSHConfig{Host: host, Adapter: adapter})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	r, err := gitread.Open(gitread.WithSSH(ctx, cfg), cfg.Location(path))
	if err != nil {
		t.Fatal(err)
	}
	openMS := float64(time.Since(start).Microseconds()) / 1000
	revision := os.Getenv("XGGIT_SSH_DIFF_REV")
	if revision == "" {
		revision = r.Head
	}
	co, err := r.Commit(ctx, revision)
	if err != nil {
		t.Fatal(err)
	}
	if len(co.Parents) == 0 {
		t.Fatal("comparison needs parent")
	}
	comp := gitread.Comparison{Old: co.Parents[0], New: co.OID}
	files, err := r.Changes(ctx, comp)
	if err != nil {
		t.Fatal(err)
	}
	var chosen []gitread.File
	if paths := os.Getenv("XGGIT_SSH_DIFF_FILES"); paths != "" {
		for _, name := range strings.Split(paths, "\n") {
			found := false
			for _, f := range files {
				if f.Path == name {
					chosen = append(chosen, f)
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("not changed: %s", name)
			}
		}
	} else {
		for _, f := range files {
			if f.Status != "D" && (strings.HasSuffix(f.Path, ".md") || strings.HasSuffix(f.Path, ".py") || strings.HasSuffix(f.Path, ".sh") || strings.HasSuffix(f.Path, ".go")) {
				chosen = append(chosen, f)
				if len(chosen) == 4 {
					break
				}
			}
		}
	}
	if len(chosen) < 2 {
		t.Fatal("need at least two changed text files", files)
	}
	// The comparison reads never intentionally modify repository metadata.
	metaRepo := *r
	metaRepo.Path = r.Common
	metaRepo.Bare = false
	before := map[string][32]byte{}
	for _, name := range []string{"HEAD", "config", "index"} {
		if data, e := metaRepo.WorkingFileContext(ctx, name, gitread.MaxBlob); e == nil {
			before[name] = sha256.Sum256(data)
		}
	}
	defer func() {
		for name, digest := range before {
			data, e := metaRepo.WorkingFileContext(context.Background(), name, gitread.MaxBlob)
			if e != nil || sha256.Sum256(data) != digest {
				t.Errorf("metadata changed: %s %v", name, e)
			}
		}
	}()
	a := &App{prefs: defaults()}
	defer a.fileCache.Close()
	p := newPage(r, "SSH diff measurement", "history")
	// The native first frame needs the installed page and its owning session.
	a.sessions = workspacenav.Of(&session{repo: r, pages: workspacenav.Of(p)})
	p.installPageState(p.WithComparison(comp))
	p.installPageState(p.WithCommit(co))
	p.files = p.files.WithFiles(files, p.Mode() == 1)
	var samples []sshDiffSample
	coldEach := os.Getenv("XGGIT_SSH_DIFF_COLD_EACH") == "1"
	measure := func(readCtx context.Context, phase string, f gitread.File) {
		if coldEach {
			a.fileCache.Clear()
		}
		t.Helper()
		clearDiagnosticStoreFixture(t)
		start := time.Now()
		apply, e := readFileLimit(readCtx, r, comp, 0, 0, "", f, gitread.MaxBlob, a)
		read := time.Since(start)
		if e != nil {
			t.Fatal(f.Path, e)
		}
		calls := diagnostic.Default.Snapshot()
		start = time.Now()
		setFileIdentity(p, f)
		a.installFileContent(p, apply)
		applyTime := time.Since(start)
		if !p.hasDiff() {
			t.Fatal("not text diff", f.Path, p.info.Notice())
		}
		sample := sshDiffSample{Phase: phase, Path: f.Path, ReadMS: float64(read.Microseconds()) / 1000, ApplyMS: float64(applyTime.Microseconds()) / 1000, Bytes: len(p.fileBody.Text()), Hunks: len(bodyDiffViewForTest(t, a, p).Visible)}
		sample.BlobSHA256 = fmt.Sprintf("%x", sha256.Sum256(p.fileBody.Raw()))
		sample.Cache = a.fileCache.Usage()
		patch, e := r.Patch(readCtx, comp, f)
		if e != nil {
			t.Fatal(e)
		}
		sample.DiffSHA256 = fmt.Sprintf("%x", sha256.Sum256(patch))
		for _, entry := range calls {
			sample.Calls = append(sample.Calls, sshDiffCall{entry.Operation, float64(entry.Duration.Microseconds()) / 1000, entry.Result})
		}
		start = time.Now()
		func() {
			defer func() {
				if recovered := recover(); recovered != nil {
					sample.FrameError = fmt.Sprint(recovered)
				}
			}()
			tt := ui.NewTester(func(c *ui.Context) { renderFileBodyTextFixture(t, c, a, p, nil) }, 1000, 600)
			tt.Frame()
		}()
		sample.FrameMS = float64(time.Since(start).Microseconds()) / 1000

		samples = append(samples, sample)
		t.Logf("%s file=%s read_ms=%.2f apply_ms=%.2f headless_frame_ms=%.2f calls=%d bytes=%d hunks=%d", phase, f.Path, sample.ReadMS, sample.ApplyMS, sample.FrameMS, len(sample.Calls), sample.Bytes, sample.Hunks)
		if sample.FrameError != "" {
			t.Logf("RENDER DEFECT file=%s: %s", f.Path, sample.FrameError)
		}
	}
	measure(ctx, "first-after-open", chosen[0])
	for round := range 5 {
		for _, f := range chosen[1:] {
			measure(ctx, fmt.Sprintf("switch-%d", round+1), f)
		}
		measure(ctx, fmt.Sprintf("return-A-%d", round+1), chosen[0])
	}
	cold, err := gitread.NewSSHTransport()
	if err != nil {
		t.Fatal(err)
	}
	defer cold.Close()
	coldCfg, err := cold.Bind(gitread.SSHConfig{Host: host, Adapter: adapter})
	if err != nil {
		t.Fatal(err)
	}
	// Use an explicit task binding: mutating Repo.Endpoint no longer replaces
	// the private binding captured at Open. Do not falsely time a warm channel.
	coldCtx := gitread.WithBinding(ctx, gitread.NewBinding(gitread.Executor{SSH: coldCfg}))
	// New transport latency must include a real load, not this App's cache.
	a.fileCache.Clear()
	measure(coldCtx, "new-private-connection", chosen[0])
	report := struct {
		Host, Repository, Commit string
		Adapter                  string
		OpenMS                   float64
		Samples                  []sshDiffSample
	}{host, path, co.OID, cfg.EffectiveAdapter(), openMS, samples}
	if out := os.Getenv("XGGIT_SSH_DIFF_REPORT"); out != "" {
		data, e := json.MarshalIndent(report, "", "  ")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(out, data, 0600); e != nil {
			t.Fatal(e)
		}
	}
	t.Logf("open_ms=%.2f commit=%s files=%d", openMS, co.OID, len(chosen))
	for _, sample := range samples {
		if sample.FrameError != "" {
			t.Errorf("backend timing retained; rendering failed for %s (%s): %s", sample.Path, sample.Phase, sample.FrameError)
		}
	}
}
