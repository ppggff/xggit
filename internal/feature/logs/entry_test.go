package logs

import (
	"strings"
	"testing"
	"time"
	"xggit/internal/diagnostic"
	"xggit/internal/logconsole"
)

func TestLatestMatchingRowsPreserveOldRareMatchesAndOrder(t *testing.T) {
	l := &Engine{}
	l.content.run = diagnostic.Default.Run()
	for i := 1; i <= 9000; i++ {
		e := diagnostic.Entry{ID: uint64(i), Run: "r", Kind: "git", Operation: "log", Result: "ok"}
		if i%3 == 0 {
			e.Result = "error"
		}
		l.content.entries = append(l.content.entries, e)
	}
	l.State.console.Result = "abnormal"
	got := l.shown()
	if len(got) != 2000 || got[0].ID != 3003 || got[1999].ID != 9000 {
		t.Fatal("cap was applied before result filter")
	}
	l.State.console.Query = "r/3 "
	got = l.shown()
	if len(got) == 0 || got[0].ID != 3 {
		t.Fatal("rare old row hidden by cap", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].ID >= got[i].ID {
			t.Fatal("not chronological")
		}
	}
}

func TestViewRefreshesEveryScopeAndReplacedSnapshot(t *testing.T) {
	run := diagnostic.Default.Run()
	base := []diagnostic.Entry{
		{ID: 1, Run: run, Kind: "app", Operation: "load-file", Repository: "repo-1", Result: "running", ActionID: "a"},
		{ID: 2, Run: run, Kind: "git", Operation: "show", Repository: "repo-1", Parent: 1, Result: "error", ActionID: "a"},
		{ID: 3, Run: "previous", Kind: "git", Operation: "log", Repository: "repo-2", Result: "ok", ActionID: "b"},
	}
	for _, tc := range []struct {
		name string
		edit func(*logconsole.State)
		ids  []uint64
	}{
		{"source", func(d *logconsole.State) { d.Source = "current" }, []uint64{1, 2}},
		{"previous", func(d *logconsole.State) { d.Source = "previous" }, []uint64{3}},
		{"repository", func(d *logconsole.State) { d.Repository = repositoryKey(base[2]) }, []uint64{3}},
		{"kind", func(d *logconsole.State) { d.Kind = "app" }, []uint64{1}},
		{"operation descendants", func(d *logconsole.State) { d.Operation = "load-file" }, []uint64{1, 2}},
		{"task", func(d *logconsole.State) { d.Task = joinKey(run, 2) }, []uint64{2}},
		{"wrong task run", func(d *logconsole.State) { d.Task = joinKey("previous", 2) }, nil},
		{"level", func(d *logconsole.State) { d.Level = "ERROR" }, []uint64{2}},
		{"query", func(d *logconsole.State) { d.Query = "  SHOW " }, []uint64{2}},
		{"action", func(d *logconsole.State) { d.Action = "b" }, []uint64{3}},
		{"result", func(d *logconsole.State) { d.Result = "running" }, []uint64{1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Populate using the old scope, then mutate only the requested field.
			l := &Engine{content: content{run: run, entries: base}}
			l.rows()
			tc.edit(&l.State.console)
			rows := l.rows()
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
	l := &Engine{content: content{run: run, entries: base}}
	l.rows()
	// Live polls replace snapshots, including completions with identical length.
	replacement := append([]diagnostic.Entry(nil), base...)
	replacement[0].Result = "ok"
	l.content.entries = replacement
	if l.rows()[0].entry.Result != "ok" {
		t.Fatal("stale completion")
	}
	l.content.entries = append(replacement, diagnostic.Entry{ID: 4, Run: run})
	if len(l.rows()) != 4 {
		t.Fatal("stale new arrival")
	}
	l.content.entries = nil
	if len(l.rows()) != 0 {
		t.Fatal("clear retained rows")
	}
}

func TestTreeUsesRunIdentityAndRetainsOrphansAndCycles(t *testing.T) {
	entries := []diagnostic.Entry{{Run: "a", ID: 1}, {Run: "a", ID: 2, Parent: 1}, {Run: "b", ID: 2, Parent: 1}, {Run: "a", ID: 3, Parent: 4}, {Run: "a", ID: 4, Parent: 3}}
	rows := tree(entries)
	if len(rows) != 5 {
		t.Fatal(rows)
	}
	seen := map[string]bool{}
	for _, row := range rows {
		key := Key(row.entry)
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
func TestSectionsKeepRawBytesAndMarkPartialCapture(t *testing.T) {
	e := diagnostic.Entry{Detail: &diagnostic.Detail{Executable: "git", Args: []string{"show", "a'b"}, Stdout: []byte{0, 255, 10}, Stderr: []byte("error"), OutputBytes: 100, OutputTruncated: true, Incomplete: true}}
	text, note := sectionText(e, "stdout"), sectionNote(e, "stdout", func(key string) string { return key })
	if !strings.Contains(text, "AP8K") || !strings.Contains(note, "截断") || !strings.Contains(note, "执行未完成") {
		t.Fatal(text, note)
	}
	if string(sectionBytes(e, "stdout")) != string([]byte{0, 255, 10}) {
		t.Fatal("raw export altered binary output")
	}
	if string(sectionBytes(e, "stderr")) != "error" || !strings.Contains(commandLine(e.Detail), "'\\''") {
		t.Fatal("section mixup or quoting")
	}
}
func TestLogLevelsFilterPersistAndRemainDistinctFromCapture(t *testing.T) {
	l := &Engine{}
	l.content.run = diagnostic.Default.Run()
	l.content.entries = []diagnostic.Entry{{ID: 1, Kind: "git", Result: "exit", ExitCode: 1}, {ID: 2, Kind: "git", Result: "timeout"}, {ID: 3, Kind: "git", Result: "exit", ExitCode: 128}}
	l.State.console.Level = "WARN"
	if got := l.shown(); len(got) != 1 || got[0].ID != 2 {
		t.Fatal(got)
	}
	other := &Engine{}
	other.Restore(l.Save())
	if other.Console().Level != "WARN" {
		t.Fatal("level filter lost")
	}
	l.State.console.Level = "ERROR"
	if got := l.shown(); len(got) != 1 || got[0].ID != 3 {
		t.Fatal(got)
	}
	l.State.console.Level = "all"
	l.State.console.Query = "info"
	if got := l.shown(); len(got) != 1 || got[0].ID != 1 {
		t.Fatal(got)
	}
}
func TestRunRepositoryAndTaskFilters(t *testing.T) {
	l := &Engine{}
	l.content.run = diagnostic.Default.Run()
	now := time.Now()
	run := diagnostic.Default.Run()
	l.content.entries = []diagnostic.Entry{
		{ID: 1, Run: "old", Started: now.Add(-time.Hour), Kind: "app", Operation: "load-history", Repository: "repo-1", Result: "running"},
		{ID: 1, Run: run, Started: now, Kind: "app", Operation: "load-history", Repository: "repo-2", Result: "running"},
		{ID: 2, Parent: 1, Run: run, Started: now, Kind: "git", Operation: "log", Repository: "repo-2", Result: "ok"},
		{ID: 3, Run: run, Started: now, Kind: "app", Operation: "load-file", Repository: "repo-2", Result: "error"},
	}
	l.content.entries = diagnostic.MergeEntries(l.content.entries, nil, run)
	l.State.console.Source = "previous"
	if got := l.shown(); len(got) != 1 || got[0].Result != "interrupted" {
		t.Fatal(got)
	}
	l.State.console.Source = "current"
	l.State.console.Operation = "load-history"
	if got := l.shown(); len(got) != 2 || got[1].Operation != "log" {
		t.Fatal(got)
	}
	l.State.console.Kind = "git"
	l.State.console.Repository = "repo-2 @" + shortRun(run)
	if got := l.shown(); len(got) != 1 || got[0].Parent != 1 {
		t.Fatal(got)
	}
	l.State.console.Result = "running"
	if len(l.shown()) != 0 {
		t.Fatal("completed Git call shown as running")
	}
}

func TestFilterBeforeDisplayCap(t *testing.T) {
	l := &Engine{}
	l.content.run = diagnostic.Default.Run()
	now := time.Now()
	run := diagnostic.Default.Run()
	l.content.entries = []diagnostic.Entry{{ID: 1, Run: "older", Started: now.Add(-time.Hour), Kind: "app", Operation: "load-file", Repository: "repo-1", Result: "ok"}, {ID: 1, Run: run, Started: now, Kind: "app", Operation: "load-history", Repository: "repo-2", Result: "running"}}
	for i := 2; i < diagnostic.ArchiveCapacity+10; i++ {
		l.content.entries = append(l.content.entries, diagnostic.Entry{ID: uint64(i), Run: run, Started: now, Kind: "git", Operation: "log", Repository: "repo-2", Result: "ok", Parent: 1})
	}
	if merged := diagnostic.MergeEntries(l.content.entries, nil, run); len(merged) != len(l.content.entries) {
		t.Fatal("full export source clipped to display cap")
	}
	l.State.console.Source = "previous"
	if got := l.shown(); len(got) != 1 || got[0].Run != "older" {
		t.Fatal("old run hidden by current traffic")
	}
	l.State.console.Source = "current"
	l.State.console.Result = "running"
	if got := l.shown(); len(got) != 1 || got[0].ID != 1 {
		t.Fatal("active task hidden by current traffic")
	}
}
