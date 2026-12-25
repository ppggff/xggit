package app

import (
	"context"
	"strings"
	"testing"
	"time"
	"xggit/internal/colors"
	"xggit/internal/diagnostic"
	"xggit/internal/feature/logs"
	"xggit/internal/gitread"
	"xggit/internal/preferences"
	"xggit/internal/previewexec"

	"github.com/egoist/mygo/ui"
)

func TestDiagnosticReportAndFailureFilter(t *testing.T) {
	a := &App{prefs: defaults()}
	setLogs(a, func(v *logs.Saved) {
		v.Diagnostics, v.DiagnosticFilter, v.DiagnosticSource = true, "仅异常", "全部运行"
	})
	showLogs(a, []gitread.Diagnostic{{ID: 1, Operation: "log", Result: "ok"}, {ID: 2, Operation: "cat-file", Result: "object-unavailable"}, {ID: 3, Operation: "config", Result: "exit", ExitCode: 1}, {ID: 4, Operation: "log", Result: "timeout"}}...)
	report := logReport(t, a)
	if !strings.Contains(report, "object-unavailable") || !strings.Contains(report, "timeout") || strings.Contains(report, "config ") || strings.Contains(report, " ok") {
		t.Fatal(report)
	}
	setLogs(a, func(v *logs.Saved) { v.DiagnosticFilter = "全部" })
	if !strings.Contains(logReport(t, a), "exit (1)") {
		t.Fatal("lost expected exit information")
	}
}
func TestDiagnosticsConsoleFitsAndCloses(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		for _, height := range []int{360, 650} {
			a := &App{prefs: defaults()}
			setLogs(a, func(v *logs.Saved) { v.Diagnostics = true })
			tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(colors.Theme("")); a.logsView(c) }, 757, height)
			tt.SetLocale(locale)
			label := localize(locale, "关闭")
			r, ok := tt.Find(label)
			if !ok || r.Y+r.H > float32(height) || r.X+r.W > 757 {
				t.Fatal(locale, height, r, ok)
			}
			if err := tt.Click(label); err != nil || a.logs.State.Open() {
				t.Fatal(err, "did not close")
			}
		}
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
	editForm(a, func(f *preferences.Form) { f.Diagnostics.Level = "debug" })
	editForm(a, func(f *preferences.Form) { f.Diagnostics.CaptureGit = true })
	editForm(a, func(f *preferences.Form) { f.Diagnostics.Save = false })
	editForm(a, func(f *preferences.Form) { f.Diagnostics.Files = 5 })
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
	setLogs(a, func(v *logs.Saved) { v.Diagnostics = true })
	e := diagnostic.Entry{ID: 1, Run: "r", Kind: "git", Operation: "show", Result: "ok", Detail: &diagnostic.Detail{Executable: "git", Args: []string{"show", "path with ' quote"}, Stdout: []byte{0, 255, 10}, OutputBytes: 3}}
	showLogRecord(a, e, "stdout")
	text := logText(t, a)
	if !strings.Contains(text, "[base64]") || !strings.Contains(diagnostic.ExportText([]diagnostic.Entry{e}, time.Now()), "AP8K") {
		t.Fatal(text)
	}
	tt := ui.NewTester(func(c *ui.Context) { c.SetTheme(colors.Theme("")); a.logsView(c) }, 757, 480)
	if err := tt.Click("关闭命令详情"); err != nil || a.logs.State.DetailOpen() {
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
