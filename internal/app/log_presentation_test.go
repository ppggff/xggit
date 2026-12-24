package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/colors"
	"xggit/internal/diagnostic"
	"xggit/internal/feature/logs"
	"xggit/internal/feature/operations"
	"xggit/internal/operation"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type diagnosticFailWriter struct{ err error }

func (w diagnosticFailWriter) Write([]byte) (int, error) { return 0, w.err }

type diagnosticCancelWriter struct {
	bytes.Buffer
	cancel context.CancelFunc
}

func (w *diagnosticCancelWriter) Write(p []byte) (int, error) {
	n, err := w.Buffer.Write(p)
	w.cancel()
	return n, err
}
func TestDiagnosticExportWriterKeepsEncodingAndStopsOnCancelOrWriteFailure(t *testing.T) {
	now := time.Unix(1234, 0)
	entries := []diagnostic.Entry{{ID: 1, Run: "r", Result: "ok"}, {ID: 2, Run: "r", Result: "exit", ExitCode: 128, Detail: &diagnostic.Detail{Executable: "git", Args: []string{"<quoted>"}, Stdout: []byte{0, 255, 10}}}}
	var expected bytes.Buffer
	for i := len(entries) - 1; i >= 0; i-- {
		expected.WriteString(diagnostic.Lines(entries[i:i+1], now))
		if entries[i].Detail != nil {
			expected.WriteString("Git detail JSON (byte streams are base64):\n")
			body, _ := json.Marshal(entries[i].Detail)
			expected.Write(body)
			expected.WriteByte('\n')
		}
	}
	var out bytes.Buffer
	if err := diagnostic.WriteExport(context.Background(), &out, entries, now); err != nil || out.String() != expected.String() {
		t.Fatal("report encoding changed", err)
	}
	sentinel := errors.New("fixture writer failed")
	if err := diagnostic.WriteExport(context.Background(), diagnosticFailWriter{sentinel}, entries, now); !errors.Is(err, sentinel) {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	w := &diagnosticCancelWriter{cancel: cancel}
	if err := diagnostic.WriteExport(ctx, w, entries, now); !errors.Is(err, context.Canceled) || bytes.Contains(w.Bytes(), []byte("#1")) {
		t.Fatal("canceled report continued", err)
	}
	if err := diagnostic.WriteExport(context.Background(), diagnosticFailWriter{io.ErrShortWrite}, entries, now); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
}

func TestDiagnosticCleanupCannotBeOverwrittenByAnOlderLivePoll(t *testing.T) {
	s := diagnostic.New()
	s.StartDisk(t.TempDir())
	prior := diagnostic.Default
	diagnostic.Default = s
	defer func() {
		diagnostic.Default = prior
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		s.Close(ctx)
	}()
	a := &App{prefs: defaults()}
	_, wait := gitSettingQueue(t, a)
	setLogs(a, func(v *logs.Saved) { v.Diagnostics = true })
	ghost := []diagnostic.Entry{{ID: 123, Run: "stale"}}
	showLogs(a, ghost...)
	logFollow(a).Busy = true
	oldSeq := logFollow(a).Seq
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.clean", `{"mode":"expired"}`))
	if got := wait(r.RequestID); got.Status != "completed" {
		t.Fatal(got)
	}
	a.completeTask(logFollow(a), oldSeq, func() { showLogs(a, ghost...) }, nil, cmdkernel.DiscardCanceledRead)
	setLogs(a, func(v *logs.Saved) { v.DiagnosticSource = "全部运行" })
	for _, e := range logState(a).Records {
		if e.Key == "stale/123" {
			t.Fatal("old poll restored cleaned rows")
		}
	}
}

func TestDiagnosticCopyRemainsExactAcrossFramesPartitionsAndRecords(t *testing.T) {
	a := &App{prefs: defaults()}
	body := append(bytes.Repeat([]byte("line\n"), 14000), 0)
	payload := strings.Repeat("line\n", 14000) + `'\x00'`
	e := diagnostic.Entry{ID: 1, Run: "r", Result: "ok", Detail: &diagnostic.Detail{Executable: "git", Args: []string{"show"}, Stdout: body, Stderr: []byte("failure"), OutputBytes: int64(len(body))}}
	showLogRecord(a, e, "stdout")
	tt := ui.NewTester(func(c *ui.Context) { a.logRecordView(c) }, 1100, 800)
	shown := func() any { v, _ := a.logs.Text(a.commandRun()); return v.Text }
	ed := shown()
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	r, ok := tt.Find("命令输出内容")
	if !ok {
		t.Fatal("no output editor")
	}
	tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, 240)
	tt.Frame()
	if logReading(a).Y <= 0 {
		t.Fatal("output wheel did not scroll")
	}
	if shown() != ed {
		t.Fatal("frame replaced reading editor")
	}
	if err := tt.Click("复制当前分区"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != payload {
		t.Fatal("copy altered display representation")
	}
	if err := tt.Click("复制整条记录"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(tt.Clipboard(), "Git detail JSON") || !strings.Contains(tt.Clipboard(), `"Stdout":`) {
		t.Fatal("whole record lost detail")
	}
	if err := tt.Click("stderr"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("复制当前分区"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != "failure" {
		t.Fatal("stale partition")
	}
	// Opening another record and restoring into a reused App must drop runtime caches.
	saved := a.logs.Save().Logs
	note := func() string { return logPanel(a).Model.Detail().Note }
	showLogRecord(a, diagnostic.Entry{ID: 2, Run: "r"}, "stdout")
	if !strings.Contains(note(), "未采集") {
		t.Fatal(note())
	}
	restoreLogs(a, saved)
	showLogs(a, e)
	if logText(t, a) != "failure" || strings.Contains(note(), "未采集") {
		t.Fatal("stale detail after restore")
	}
}

func TestOperationTaskLinkResetsUnrelatedFiltersAndIncludesDescendants(t *testing.T) {
	a, _, _ := operationFixture(t)
	_, wait := gitSettingQueue(t, a)
	setLogs(a, func(v *logs.Saved) {
		v.Logs.Query, v.DiagnosticRepository, v.DiagnosticFilter, v.DiagnosticOperation = "stale", "other", "仅异常", "load-file"
	})
	id := a.operationStore().Begin("search", "", "", "", nil)
	task := operation.Task{Run: "old", ID: 1}
	a.operationStore().Task(id, "load-history", task.Run, task.ID)
	r := a.operationStore().Snapshot()[0]
	a.invokeCommand("operations.diagnostics", "button", cmdexec.Args{Target: r.ID, Task: operations.TaskKey(task)})
	if result := wait(a.commands.order[len(a.commands.order)-1]); result.Status != "completed" {
		t.Fatal(result)
	}
	showLogs(a, []diagnostic.Entry{{Run: "old", ID: 1, ActionID: r.ID, Kind: "app", Operation: "load-history"}, {Run: "old", ID: 2, Parent: 1, ActionID: r.ID, Kind: "git"}, {Run: "old", ID: 3, Parent: 2, ActionID: r.ID, Kind: "git"}, {Run: "new", ID: 1, ActionID: r.ID, Kind: "app"}, {Run: "old", ID: 4, ActionID: "different"}}...)
	got := logState(a).Records
	if len(got) != 3 || got[2].Key != "old/3" {
		t.Fatal(got)
	}
	if a.operations.State.Open() || !a.logs.Console().FromOperations || a.logs.State.Query() != "" {
		t.Fatal("task link retains stale scope")
	}
}
func TestLogReadingStateSurvivesSessionWithoutEmbeddingOutput(t *testing.T) {
	a := &App{prefs: defaults()}
	e := diagnostic.Entry{Run: "r", ID: 1, Detail: &diagnostic.Detail{Stdout: []byte("private-body\nsecond")}}
	setLogs(a, func(v *logs.Saved) {
		v.Diagnostics = true
		v.Logs = logs.SavedConsole{Present: true, Query: "grep", DetailOpen: true, DetailRun: "r", DetailID: 1, Section: "stdout", Wrap: true, Reading: map[string]stdreader.ReadingState{"stdout": {Selections: []editor.Selection{{Anchor: 1, Head: 5}}, FindOpen: true, Find: "second"}}}
	})
	showLogs(a, e)
	logText(t, a)
	saved := a.logs.Save().Logs
	data, _ := json.Marshal(saved)
	if strings.Contains(string(data), "private-body") {
		t.Fatal("raw log body entered UI session")
	}
	b := &App{prefs: defaults()}
	setLogs(b, func(v *logs.Saved) { v.Diagnostics = true })
	restoreLogs(b, saved)
	showLogs(b, e)
	logText(t, b)
	actual := logReading(b)
	saved.Reading["stdout"].Selections[0].Anchor = 999
	if logReading(b).Selections[0].Anchor == 999 || logReading(a).Selections[0].Anchor == 999 {
		t.Fatal("snapshot or restore shared a writable selection buffer")
	}
	if actual.Find != "second" || len(actual.Selections) != 1 || actual.Selections[0].Head != 5 || !b.logs.Console().Detail.Wrap || b.logs.State.Query() != "grep" {
		t.Fatal(actual)
	}
	// New arrivals and changed counters must not recreate the editor being read.
	showLogs(b, e, diagnostic.Entry{Run: "r", ID: 2})
	if logReading(b).Selections[0].Head != 5 {
		t.Fatal("new arrival lost selection")
	}
}
func TestDiagnosticRowsOpenDetailsWithoutCommandDropdown(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		a := &App{prefs: defaults()}
		setLogs(a, func(v *logs.Saved) { v.Diagnostics, v.DiagnosticSource = true, "全部运行" })
		showLogs(a, diagnostic.Entry{ID: 1, Run: "r", Started: time.Now(), Kind: "git", Operation: "log", Result: "ok", Detail: &diagnostic.Detail{Executable: "git", Stdout: []byte("hello")}})
		tt := ui.NewTester(func(c *ui.Context) { a.logsView(c) }, 900, 650)
		tt.SetLocale(locale)
		if err := tt.Click("#1 log · " + localize(locale, "已完成")); err != nil {
			t.Fatal(err)
		}
		if !a.logs.State.DetailOpen() {
			t.Fatal("row did not open details")
		}
		if err := tt.Click("stdout"); err != nil {
			t.Fatal(err)
		}
		if a.logs.State.Section() != "stdout" || logText(t, a) != "hello" {
			t.Fatal("wrong stream")
		}
	}
}

func TestLogFollowPausesOnScrollAndNewRowsKeepReadingAnchor(t *testing.T) {
	a := &App{prefs: defaults()}
	setLogs(a, func(v *logs.Saved) { v.Diagnostics, v.DiagnosticSource = true, "全部运行" })
	entries := []diagnostic.Entry{}
	for i := 1; i <= 100; i++ {
		entries = append(entries, diagnostic.Entry{ID: uint64(i), Run: "r", Operation: "log", Result: "ok", Started: time.Now()})
	}
	showLogs(a, entries...)
	diagnosticExecute(t, a, "follow", `{"enabled":true}`)
	tt := ui.NewTester(func(c *ui.Context) { a.logsView(c) }, 900, 650)
	r, ok := tt.Find(localize("", "Git 读取日志"))
	if !ok {
		t.Fatal("no log list")
	}
	tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, -180)
	tt.Frame()
	before := a.logs.Save().Logs.Position
	if before.Following {
		t.Fatal("wheel did not pause following", before)
	}
	showLogs(a, append(entries, diagnostic.Entry{ID: 101, Run: "r", Operation: "log", Result: "ok", Started: time.Now()})...)
	tt.Frame()
	after := a.logs.Save().Logs.Position
	if after.Row != before.Row || after.Offset != before.Offset {
		t.Fatal("arrival moved reading anchor", before, after)
	}
}

func TestLogColorsHaveReadableBadgesInAllThemes(t *testing.T) {
	for _, name := range []string{"", "gitweb", "ocean", "plum", "prism-light", "prism-dark", "macos-light", "macos-dark", "accent-light", "accent-dark"} {
		theme := colors.Theme(name)
		for _, kind := range []string{"info", "success", "warn", "error"} {
			fg := logColor(theme, kind)
			for _, base := range []ui.Color{theme.Background, theme.SurfaceHover} {
				if ratio := colorContrast(fg, base); ratio < 4.5 {
					t.Fatalf("%s/%s text %.2f", name, kind, ratio)
				}
				bg := base.Mix(fg, .12)
				if ratio := colorContrast(fg, bg); ratio < 4.5 {
					t.Fatalf("%s/%s badge %.2f", name, kind, ratio)
				}
			}
		}
	}
}
func TestLogHeaderAndDataColumnsShareGeometry(t *testing.T) {
	a := &App{prefs: defaults()}
	setLogs(a, func(v *logs.Saved) { v.Diagnostics, v.DiagnosticSource = true, "全部运行" })
	showLogs(a, []diagnostic.Entry{{ID: 17, Kind: "git", Operation: "show", Result: "ok", Duration: time.Millisecond, Started: time.Date(2026, 10, 30, 13, 14, 15, 0, time.Local)}}...)
	tt := ui.NewTester(func(c *ui.Context) { a.logsView(c) }, 900, 650)
	if line, ok := tt.Find("日志表头分隔线"); !ok || line.H != 1 {
		t.Fatal("header separator stretched", line, ok)
	}
	for _, pair := range [][2]string{{"ID", "#17"}, {"耗时", "1.0 ms"}, {"时间", "13:14:15.000"}} {
		h, ok := tt.Find(pair[0])
		if !ok {
			t.Fatal(pair)
		}
		r, ok := tt.Find(pair[1])
		if !ok || h.X != r.X || h.W != r.W {
			t.Fatal(pair, h, r, ok)
		}
	}
}
