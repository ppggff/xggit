package app

import (
	"context"
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"time"
	"xggit/internal/diagnostic"
	"xggit/internal/gitread"
	"xggit/internal/previewexec"
)

func TestDiagnosticReportAndFailureFilter(t *testing.T) {
	a := &App{prefs: defaults()}
	a.diagnostic.entries = []gitread.Diagnostic{{Operation: "log", Result: "ok"}, {Operation: "cat-file", Result: "object-unavailable"}, {Operation: "config", Result: "exit", ExitCode: 1}, {Operation: "log", Result: "timeout"}}
	a.diagnostic.filter = "仅异常"
	a.diagnostic.captured = time.Now()
	report := a.diagnosticReport()
	if !strings.Contains(report, "object-unavailable") || !strings.Contains(report, "timeout") || strings.Contains(report, "config ") || strings.Contains(report, " ok") {
		t.Fatal(report)
	}
	a.diagnostic.filter = "全部"
	if !strings.Contains(a.diagnosticReport(), "exit (1)") {
		t.Fatal("lost expected exit information")
	}
}
func TestDiagnosticsConsoleFitsAndCloses(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		for _, height := range []int{360, 650} {
			a := &App{prefs: defaults()}
			a.diagnostic.open = true
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(appTheme("")); a.diagnosticsView(c) }, 757, height)
			tt.SetLocale(locale)
			label := localize(locale, "关闭")
			r, ok := tt.Find(label)
			if !ok || r.Y+r.H > float32(height) || r.X+r.W > 757 {
				t.Fatal(locale, height, r, ok)
			}
			if err := tt.Click(label); err != nil || a.diagnostic.open {
				t.Fatal(err, "did not close")
			}
		}
	}
}

func TestDiagnosticRunRepositoryAndTaskFilters(t *testing.T) {
	a := &App{prefs: defaults()}
	now := time.Now()
	run := diagnostic.Default.Run()
	a.diagnostic.entries = []diagnostic.Entry{
		{ID: 1, Run: "old", Started: now.Add(-time.Hour), Kind: "app", Operation: "load-history", Repository: "repo-1", Result: "running"},
		{ID: 1, Run: run, Started: now, Kind: "app", Operation: "load-history", Repository: "repo-2", Result: "running"},
		{ID: 2, Parent: 1, Run: run, Started: now, Kind: "git", Operation: "log", Repository: "repo-2", Result: "ok"},
		{ID: 3, Run: run, Started: now, Kind: "app", Operation: "load-file", Repository: "repo-2", Result: "error"},
	}
	a.diagnostic.entries = diagnostic.MergeEntries(a.diagnostic.entries, nil, run)
	a.diagnostic.source = "上次运行"
	if got := a.filteredDiagnostics(); len(got) != 1 || got[0].Result != "interrupted" {
		t.Fatal(got)
	}
	a.diagnostic.source = "本次运行"
	a.diagnostic.operation = "load-history"
	if got := a.filteredDiagnostics(); len(got) != 2 || got[1].Operation != "log" {
		t.Fatal(got)
	}
	a.diagnostic.kind = "Git 调用"
	a.diagnostic.repository = "repo-2 @" + shortRun(run)
	if got := a.filteredDiagnostics(); len(got) != 1 || got[0].Parent != 1 {
		t.Fatal(got)
	}
	a.diagnostic.filter = "正在运行"
	if len(a.filteredDiagnostics()) != 0 {
		t.Fatal("completed Git call shown as running")
	}
}

func TestDiagnosticsFilterBeforeDisplayCap(t *testing.T) {
	a := &App{prefs: defaults()}
	now := time.Now()
	run := diagnostic.Default.Run()
	a.diagnostic.entries = []diagnostic.Entry{{ID: 1, Run: "older", Started: now.Add(-time.Hour), Kind: "app", Operation: "load-file", Repository: "repo-1", Result: "ok"}, {ID: 1, Run: run, Started: now, Kind: "app", Operation: "load-history", Repository: "repo-2", Result: "running"}}
	for i := 2; i < diagnostic.ArchiveCapacity+10; i++ {
		a.diagnostic.entries = append(a.diagnostic.entries, diagnostic.Entry{ID: uint64(i), Run: run, Started: now, Kind: "git", Operation: "log", Repository: "repo-2", Result: "ok", Parent: 1})
	}
	if merged := diagnostic.MergeEntries(a.diagnostic.entries, nil, run); len(merged) != len(a.diagnostic.entries) {
		t.Fatal("full export source clipped to display cap")
	}
	a.diagnostic.source = "上次运行"
	if got := a.filteredDiagnostics(); len(got) != 1 || got[0].Run != "older" {
		t.Fatal("old run hidden by current traffic")
	}
	a.diagnostic.source = "本次运行"
	a.diagnostic.filter = "正在运行"
	if got := a.filteredDiagnostics(); len(got) != 1 || got[0].ID != 1 {
		t.Fatal("active task hidden by current traffic")
	}
}

func TestTextImageSniffingDoesNotCreateFalseDiagnosticFailure(t *testing.T) {
	before := diagnostic.Default.Snapshot()
	a := &App{}
	_, _ = a.fileReader().previewImage(context.Background(), "notes.md", []byte("ordinary text"))
	after := diagnostic.Default.Snapshot()
	if len(after) != len(before) {
		t.Fatal("unsupported ordinary text was logged as a rendering error")
	}
	if !previewexec.ImageExtension("diagram.SVG") || !previewexec.ImageExtension("photo.png") || previewexec.ImageExtension("file.go") {
		t.Fatal("preview trace classification changed")
	}
}

func TestDetailedSettingsAreDraftedPersistedAndKeptSeparate(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := &App{prefs: defaults()}
	installSettingsViewFixture(a)
	a.settingsDraft.Diagnostics.Level = "debug"
	a.settingsDraft.Diagnostics.CaptureGit = true
	a.settingsDraft.Diagnostics.Save = false
	a.settingsDraft.Diagnostics.Files = 5
	if a.prefs.Diagnostics.CaptureGit {
		t.Fatal("draft leaked")
	}
	a.applySettings()
	a.save()
	b := &App{}
	b.load()
	if b.prefs.Diagnostics.Level != "debug" || !b.prefs.Diagnostics.CaptureGit || b.prefs.Diagnostics.Save || b.prefs.Diagnostics.Files != 5 {
		t.Fatal(b.prefs.Diagnostics)
	}
}
func TestCommandDetailsModalAndExportPreserveBinary(t *testing.T) {
	a := &App{prefs: defaults()}
	a.diagnostic.open = true
	a.diagnostic.detailOpen = true
	a.diagnostic.detail = diagnostic.Entry{ID: 1, Kind: "git", Operation: "show", Result: "ok", Detail: &diagnostic.Detail{Executable: "git", Args: []string{"show", "path with ' quote"}, Stdout: []byte{0, 255, 10}, OutputBytes: 3}}
	text := diagnosticDetailText(a.diagnostic.detail)
	if !strings.Contains(text, "[base64]") || !strings.Contains(diagnostic.ExportText([]diagnostic.Entry{a.diagnostic.detail}, time.Now()), "AP8K") {
		t.Fatal(text)
	}
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(appTheme("")); a.diagnosticsView(c) }, 757, 480)
	if err := tt.Click("关闭命令详情"); err != nil || a.diagnostic.detailOpen {
		t.Fatal(err)
	}
}
func TestStoppedRecordingDoesNotMakeCompletedArchivalSpanRunForever(t *testing.T) {
	run := diagnostic.Default.Run()
	e := diagnostic.Entry{ID: 1, Run: run, Result: "running"}
	got := diagnostic.MergeEntries([]diagnostic.Entry{e}, nil, run)
	if len(got) != 1 || got[0].Result != "unobserved" {
		t.Fatal(got)
	}
}
