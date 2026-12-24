package app

import "xggit/internal/stdreader"

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/diagnostic"
	"xggit/internal/operation"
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

func TestDiagnosticLatestMatchingRowsPreserveOldRareMatchesAndOrder(t *testing.T) {
	a := &App{prefs: defaults()}
	for i := 1; i <= 9000; i++ {
		e := diagnostic.Entry{ID: uint64(i), Run: "r", Kind: "git", Operation: "log", Result: "ok"}
		if i%3 == 0 {
			e.Result = "error"
		}
		a.diagnostic.entries = append(a.diagnostic.entries, e)
	}
	a.diagnostic.filter = "仅异常"
	got := a.filteredDiagnostics()
	if len(got) != 2000 || got[0].ID != 3003 || got[1999].ID != 9000 {
		t.Fatal("cap was applied before result filter")
	}
	a.diagnostic.query = "r/3 "
	got = a.filteredDiagnostics()
	if len(got) == 0 || got[0].ID != 3 {
		t.Fatal("rare old row hidden by cap", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].ID >= got[i].ID {
			t.Fatal("not chronological")
		}
	}
}

func TestLiveDiagnosticsReusesOnlyIdenticalPublishedSnapshots(t *testing.T) {
	archive := []diagnostic.Entry{{ID: 1, Run: "old", Started: time.Unix(1, 0), Result: "ok"}, {ID: 1, Run: "r", Started: time.Unix(2, 0), Result: "running"}}
	memory := []diagnostic.Entry{{ID: 1, Run: "r", Started: time.Unix(2, 0), Result: "running", Detail: &diagnostic.Detail{Stdout: []byte("body")}}}
	first := mergeLiveDiagnostics(diagnosticLiveCache{}, archive, memory, nil, "r")
	copyMemory := []diagnostic.Entry{{ID: 1, Run: "r", Started: time.Unix(2, 0), Result: "running", Detail: &diagnostic.Detail{Stdout: []byte("body")}}}
	again := mergeLiveDiagnostics(first, archive, copyMemory, first.entries, "r")
	if diagnosticSliceIdentity(again.entries) != diagnosticSliceIdentity(first.entries) {
		t.Fatal("idle poll rebuilt entries")
	}
	for _, tc := range []struct {
		name   string
		change func() ([]diagnostic.Entry, []diagnostic.Entry, []diagnostic.Entry, string)
	}{
		{"completion", func() ([]diagnostic.Entry, []diagnostic.Entry, []diagnostic.Entry, string) {
			v := append([]diagnostic.Entry(nil), memory...)
			v[0].Result = "ok"
			return archive, v, first.entries, "r"
		}},
		{"body", func() ([]diagnostic.Entry, []diagnostic.Entry, []diagnostic.Entry, string) {
			v := append([]diagnostic.Entry(nil), memory...)
			v[0].Detail = &diagnostic.Detail{Stdout: []byte("changed")}
			return archive, v, first.entries, "r"
		}},
		{"eviction", func() ([]diagnostic.Entry, []diagnostic.Entry, []diagnostic.Entry, string) {
			return archive, nil, first.entries, "r"
		}},
		{"archive replacement", func() ([]diagnostic.Entry, []diagnostic.Entry, []diagnostic.Entry, string) {
			return append([]diagnostic.Entry(nil), archive...), memory, first.entries, "r"
		}},
		{"published replacement", func() ([]diagnostic.Entry, []diagnostic.Entry, []diagnostic.Entry, string) {
			return archive, memory, append([]diagnostic.Entry(nil), first.entries...), "r"
		}},
		{"run change", func() ([]diagnostic.Entry, []diagnostic.Entry, []diagnostic.Entry, string) {
			return archive, memory, first.entries, "other"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ar, mem, pub, run := tc.change()
			got := mergeLiveDiagnostics(first, ar, mem, pub, run)
			if diagnosticSliceIdentity(got.entries) == diagnosticSliceIdentity(first.entries) {
				t.Fatal("stale reuse")
			}
			if !reflect.DeepEqual(got.entries, diagnostic.MergeEntries(ar, mem, run)) {
				t.Fatal("merge semantics changed")
			}
		})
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
	a.diagnostic.open = true
	ghost := []diagnostic.Entry{{ID: 123, Run: "stale"}}
	a.diagnostic.entries = ghost
	a.diagnostic.liveJob.Busy = true
	oldSeq := a.diagnostic.liveJob.Seq
	r := a.ExecuteUICommand(a.pageCommandRequest("diagnostics.clean", `{"mode":"expired"}`))
	if got := wait(r.RequestID); got.Status != "completed" {
		t.Fatal(got)
	}
	a.completeTask(&a.diagnostic.liveJob, oldSeq, func() { a.diagnostic.entries = ghost }, nil, cmdkernel.DiscardCanceledRead)
	for _, e := range a.diagnostic.entries {
		if e.Run == "stale" && e.ID == 123 {
			t.Fatal("old poll restored cleaned rows")
		}
	}
}

func TestDiagnosticViewRefreshesEveryScopeAndReplacedSnapshot(t *testing.T) {
	a := &App{prefs: defaults()}
	run := diagnostic.Default.Run()
	base := []diagnostic.Entry{
		{ID: 1, Run: run, Kind: "app", Operation: "load-file", Repository: "repo-1", Result: "running", ActionID: "a"},
		{ID: 2, Run: run, Kind: "git", Operation: "show", Repository: "repo-1", Parent: 1, Result: "error", ActionID: "a"},
		{ID: 3, Run: "previous", Kind: "git", Operation: "log", Repository: "repo-2", Result: "ok", ActionID: "b"},
	}
	a.diagnostic.entries = base
	for _, tc := range []struct {
		name string
		edit func(*diagnosticState)
		ids  []uint64
	}{
		{"source", func(d *diagnosticState) { d.source = "本次运行" }, []uint64{1, 2}},
		{"previous", func(d *diagnosticState) { d.source = "上次运行" }, []uint64{3}},
		{"repository", func(d *diagnosticState) { d.repository = diagnosticRepoKey(base[2]) }, []uint64{3}},
		{"kind", func(d *diagnosticState) { d.kind = "应用任务" }, []uint64{1}},
		{"operation descendants", func(d *diagnosticState) { d.operation = "load-file" }, []uint64{1, 2}},
		{"task", func(d *diagnosticState) { d.taskRun, d.taskID = run, 2 }, []uint64{2}},
		{"wrong task run", func(d *diagnosticState) { d.taskRun, d.taskID = "previous", 2 }, nil},
		{"level", func(d *diagnosticState) { d.level = "ERROR" }, []uint64{2}},
		{"query", func(d *diagnosticState) { d.query = "  SHOW " }, []uint64{2}},
		{"action", func(d *diagnosticState) { d.actionID = "b" }, []uint64{3}},
		{"result", func(d *diagnosticState) { d.filter = "正在运行" }, []uint64{1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Populate using the old scope, then mutate only the requested field.
			a.diagnostic = diagnosticState{entries: base}
			a.diagnosticRows()
			tc.edit(&a.diagnostic)
			rows := a.diagnosticRows()
			if len(rows) != len(tc.ids) {
				t.Fatalf("got %v want %v", rows, tc.ids)
			}
			for i, id := range tc.ids {
				if rows[i].entry.ID != id {
					t.Fatal(rows, tc.ids)
				}
			}
		})
	}
	a.diagnostic = diagnosticState{entries: base}
	a.diagnosticRows()
	// Live polls replace snapshots, including completions with identical length.
	replacement := append([]diagnostic.Entry(nil), base...)
	replacement[0].Result = "ok"
	a.diagnostic.entries = replacement
	if a.diagnosticRows()[0].entry.Result != "ok" {
		t.Fatal("stale completion")
	}
	a.diagnostic.entries = append(replacement, diagnostic.Entry{ID: 4, Run: run})
	if len(a.diagnosticRows()) != 4 {
		t.Fatal("stale new arrival")
	}
	a.diagnostic.entries = nil
	if len(a.diagnosticRows()) != 0 {
		t.Fatal("clear retained rows")
	}
}

func TestDiagnosticCopyRemainsExactAcrossFramesPartitionsAndRecords(t *testing.T) {
	a := &App{prefs: defaults()}
	body := append(bytes.Repeat([]byte("line\n"), 14000), 0)
	e := diagnostic.Entry{ID: 1, Run: "r", Result: "ok", Detail: &diagnostic.Detail{Executable: "git", Args: []string{"show"}, Stdout: body, Stderr: []byte("failure"), OutputBytes: int64(len(body))}}
	seedDiagnosticDetail(a, e)
	a.diagnostic.detailSection = "stdout"
	tt := ui.NewTester(func(c *ui.Context) { a.diagnosticDetailView(c) }, 1100, 800)
	ed := a.diagnosticText()
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	r, ok := tt.Find("命令输出内容")
	if !ok {
		t.Fatal("no output editor")
	}
	tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, 240)
	tt.Frame()
	if diagnosticReadingForTest(a).Y <= 0 {
		t.Fatal("output wheel did not scroll")
	}
	if a.diagnosticText() != ed {
		t.Fatal("frame replaced reading editor")
	}
	if err := tt.Click("复制当前分区"); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != diagnosticPayload(body) {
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
	saved := a.snapshotLogView()
	seedDiagnosticDetail(a, diagnostic.Entry{ID: 2, Run: "r"})
	if !strings.Contains(a.diagnosticNote("en"), "not captured") {
		t.Fatal(a.diagnosticNote("en"))
	}
	a.restoreLogView(saved)
	a.diagnostic.entries = []diagnostic.Entry{e}
	a.resolveDiagnosticDetail()
	if a.diagnosticText().String() != "failure" || strings.Contains(a.diagnosticNote("en"), "not captured") {
		t.Fatal("stale detail after restore")
	}
}

func TestDiagnosticTreeUsesRunIdentityAndRetainsOrphansAndCycles(t *testing.T) {
	entries := []diagnostic.Entry{{Run: "a", ID: 1}, {Run: "a", ID: 2, Parent: 1}, {Run: "b", ID: 2, Parent: 1}, {Run: "a", ID: 3, Parent: 4}, {Run: "a", ID: 4, Parent: 3}}
	rows := diagnosticTree(entries)
	if len(rows) != 5 {
		t.Fatal(rows)
	}
	seen := map[string]bool{}
	for _, row := range rows {
		key := diagnosticKey(row.entry)
		if seen[key] {
			t.Fatal("duplicate", key)
		}
		seen[key] = true
		if row.entry.Run == "a" && row.entry.ID == 2 && row.depth != 1 {
			t.Fatal(row)
		}
		if row.entry.Run == "b" && row.depth != 0 {
			t.Fatal("attached orphan to another run", row)
		}
	}
}
func TestOperationTaskLinkResetsUnrelatedFiltersAndIncludesDescendants(t *testing.T) {
	a, _, _ := operationFixture(t)
	_, wait := gitSettingQueue(t, a)
	a.diagnostic.query = "stale"
	a.diagnostic.repository = "other"
	a.diagnostic.filter = "仅异常"
	a.diagnostic.operation = "load-file"
	id := a.operationStore().Begin("search", "", "", "", nil)
	task := operation.Task{Run: "old", ID: 1}
	a.operationStore().Task(id, "load-history", task.Run, task.ID)
	r := a.operationStore().Snapshot()[0]
	a.invokeCommand("operations.diagnostics", "button", cmdexec.Args{Target: r.ID, Task: operationTaskKey(task)})
	if result := wait(a.commands.order[len(a.commands.order)-1]); result.Status != "completed" {
		t.Fatal(result)
	}
	a.diagnostic.entries = []diagnostic.Entry{{Run: "old", ID: 1, ActionID: r.ID, Kind: "app", Operation: "load-history"}, {Run: "old", ID: 2, Parent: 1, ActionID: r.ID, Kind: "git"}, {Run: "old", ID: 3, Parent: 2, ActionID: r.ID, Kind: "git"}, {Run: "new", ID: 1, ActionID: r.ID, Kind: "app"}, {Run: "old", ID: 4, ActionID: "different"}}
	got := a.filteredDiagnostics()
	if len(got) != 3 || got[2].ID != 3 {
		t.Fatal(got)
	}
	if a.actionView.open || !a.diagnostic.fromOperations || a.diagnostic.query != "" {
		t.Fatal("task link retains stale scope")
	}
}
func TestDiagnosticSectionsKeepRawBytesAndMarkPartialCapture(t *testing.T) {
	e := diagnostic.Entry{Detail: &diagnostic.Detail{Executable: "git", Args: []string{"show", "a'b"}, Stdout: []byte{0, 255, 10}, Stderr: []byte("error"), OutputBytes: 100, OutputTruncated: true, Incomplete: true}}
	text, note := diagnosticSection(e, "stdout", "en")
	if !strings.Contains(text, "AP8K") || !strings.Contains(note, "Truncated") || !strings.Contains(note, "incomplete") {
		t.Fatal(text, note)
	}
	if string(diagnosticSectionBytes(e, "stdout")) != string([]byte{0, 255, 10}) {
		t.Fatal("raw export altered binary output")
	}
	if string(diagnosticSectionBytes(e, "stderr")) != "error" || !strings.Contains(diagnosticCommand(e.Detail), "'\\''") {
		t.Fatal("section mixup or quoting")
	}
}
func TestLogReadingStateSurvivesSessionWithoutEmbeddingOutput(t *testing.T) {
	a := &App{prefs: defaults()}
	e := diagnostic.Entry{Run: "r", ID: 1, Detail: &diagnostic.Detail{Stdout: []byte("private-body\nsecond")}}
	seedDiagnosticDetail(a, e)
	a.diagnostic.query = "grep"
	a.diagnostic.detailSection = "stdout"
	a.diagnostic.detailWrap = true
	a.diagnosticText()
	a.installDiagnosticReading("stdout", stdreader.ReadingState{Selections: []editor.Selection{{Anchor: 1, Head: 5}}, FindOpen: true, Find: "second"})
	saved := a.snapshotLogView()
	data, _ := json.Marshal(saved)
	if strings.Contains(string(data), "private-body") {
		t.Fatal("raw log body entered UI session")
	}
	b := &App{prefs: defaults()}
	b.restoreLogView(saved)
	b.diagnostic.entries = []diagnostic.Entry{e}
	b.resolveDiagnosticDetail()
	actual := diagnosticReadingForTest(b)
	saved.Reading["stdout"].Selections[0].Anchor = 999
	if b.diagnostic.detailReading["stdout"].Selections[0].Anchor == 999 || diagnosticReadingForTest(a).Selections[0].Anchor == 999 {
		t.Fatal("snapshot or restore shared a writable selection buffer")
	}
	if actual.Find != "second" || len(actual.Selections) != 1 || actual.Selections[0].Head != 5 || !b.diagnostic.detailWrap || b.diagnostic.query != "grep" {
		t.Fatal(actual)
	}
	// New arrivals and changed counters must not recreate the editor being read.
	b.diagnostic.entries = append(b.diagnostic.entries, diagnostic.Entry{Run: "r", ID: 2})
	b.resolveDiagnosticDetail()
	if diagnosticReadingForTest(b).Selections[0].Head != 5 {
		t.Fatal("new arrival lost selection")
	}
}
func TestDiagnosticRowsOpenDetailsWithoutCommandDropdown(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		a := &App{prefs: defaults()}
		a.diagnostic.open = true
		a.diagnostic.entries = []diagnostic.Entry{{ID: 1, Run: "r", Started: time.Now(), Kind: "git", Operation: "log", Result: "ok", Detail: &diagnostic.Detail{Executable: "git", Stdout: []byte("hello")}}}
		tt := ui.NewTester(func(c *ui.Context) { a.diagnosticsView(c) }, 900, 650)
		tt.SetLocale(locale)
		if err := tt.Click("#1 log · " + diagnosticStatus(a.diagnostic.entries[0], locale)); err != nil {
			t.Fatal(err)
		}
		if !a.diagnostic.detailOpen {
			t.Fatal("row did not open details")
		}
		if err := tt.Click("stdout"); err != nil {
			t.Fatal(err)
		}
		if a.diagnostic.detailSection != "stdout" || a.diagnosticText().String() != "hello" {
			t.Fatal("wrong stream")
		}
	}
}

func TestLogFollowPausesOnScrollAndNewRowsKeepReadingAnchor(t *testing.T) {
	a := &App{prefs: defaults()}
	d := &a.diagnostic
	d.open = true
	d.follow = true
	d.followEpoch++
	d.listInitialized = true
	for i := 1; i <= 100; i++ {
		d.entries = append(d.entries, diagnostic.Entry{ID: uint64(i), Run: "r", Operation: "log", Result: "ok", Started: time.Now()})
	}
	tt := ui.NewTester(func(c *ui.Context) { a.diagnosticsView(c) }, 900, 650)
	r, ok := tt.Find(localize("", "Git 读取日志"))
	if !ok {
		t.Fatal("no log list")
	}
	tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, -180)
	tt.Frame()
	before := a.diagnosticConsoleReadingValue().Position
	if before.Following {
		t.Fatal("wheel did not pause following", before)
	}
	d.entries = append(d.entries, diagnostic.Entry{ID: 101, Run: "r", Operation: "log", Result: "ok", Started: time.Now()})
	tt.Frame()
	after := a.diagnosticConsoleReadingValue().Position
	if after.Row != before.Row || after.Offset != before.Offset {
		t.Fatal("arrival moved reading anchor", before, after)
	}
}

func TestLogLevelsFilterPersistAndRemainDistinctFromCapture(t *testing.T) {
	a := &App{prefs: defaults()}
	a.diagnostic.entries = []diagnostic.Entry{{ID: 1, Kind: "git", Result: "exit", ExitCode: 1}, {ID: 2, Kind: "git", Result: "timeout"}, {ID: 3, Kind: "git", Result: "exit", ExitCode: 128}}
	a.diagnostic.level = "WARN"
	if got := a.filteredDiagnostics(); len(got) != 1 || got[0].ID != 2 {
		t.Fatal(got)
	}
	b := &App{prefs: defaults()}
	b.restoreLogView(a.snapshotLogView())
	if b.diagnostic.level != "WARN" {
		t.Fatal("level filter lost")
	}
	a.diagnostic.level = "ERROR"
	if got := a.filteredDiagnostics(); len(got) != 1 || got[0].ID != 3 {
		t.Fatal(got)
	}
	a.diagnostic.level = "全部级别"
	a.diagnostic.query = "info"
	if got := a.filteredDiagnostics(); len(got) != 1 || got[0].ID != 1 {
		t.Fatal(got)
	}
}
func TestLogColorsHaveReadableBadgesInAllThemes(t *testing.T) {
	for _, name := range []string{"", "gitweb", "ocean", "plum", "prism-light", "prism-dark", "macos-light", "macos-dark", "accent-light", "accent-dark"} {
		theme := appTheme(name)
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
	a.diagnostic.open = true
	a.diagnostic.entries = []diagnostic.Entry{{ID: 17, Kind: "git", Operation: "show", Result: "ok", Duration: time.Millisecond, Started: time.Date(2026, 10, 30, 13, 14, 15, 0, time.Local)}}
	tt := ui.NewTester(func(c *ui.Context) { a.diagnosticsView(c) }, 900, 650)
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

// A component fixture installs a record directly. User selection is tested
// through diagnostics.select; no retired production opener is retained for it.
func seedDiagnosticDetail(a *App, e diagnostic.Entry) {
	d := &a.diagnostic
	d.detail = diagnostic.CloneEntry(e)
	d.detailOpen, d.detailLoaded = true, true
	d.detailSection = "命令"
	d.detailTexts, d.detailNotes, d.detailReading = nil, nil, nil
}
