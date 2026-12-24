package logs

import (
	"encoding/json"
	"reflect"
	"testing"

	"xggit/internal/logconsole"
	"xggit/internal/stdreader"
	"xggit/internal/stdwidgets"
)

func TestSavedConsoleComesBack(t *testing.T) {
	v := Saved{Diagnostics: true, DiagnosticX: 3, DiagnosticY: 4, DiagnosticFilter: "仅异常", DiagnosticSource: "上次运行", DiagnosticRepository: "repo-1", DiagnosticKind: "Git 调用", DiagnosticOperation: "log", DiagnosticAction: "action-A",
		Logs: SavedConsole{Present: true, Level: "WARN", TaskRun: "older", TaskID: 7, Query: "needle", FromOperations: true, Position: stdwidgets.ListPosition{Row: 9, Offset: 2.5}, Anchor: "older/9", Follow: true, DetailOpen: true, DetailRun: "older", DetailID: 9, Section: "命令", Wrap: true,
			Reading: map[string]stdreader.ReadingState{"stdout": {Find: "draft", FindOpen: true}}}}
	s := Restore(v)
	if got := s.Save(); !reflect.DeepEqual(got, v) {
		t.Fatalf("got %+v\nwant %+v", got, v)
	}
	c := s.console
	if c.Source != "previous" || c.Kind != "git" || c.Result != "abnormal" || c.Task != "older/7" || c.Detail.Key != "older/9" || c.Detail.Section != "command" || !s.initialized {
		t.Fatal(c)
	}
	// The state does not share the readings with what it came from.
	v.Logs.Reading["stdout"] = stdreader.ReadingState{Find: "changed"}
	if s.reading("stdout").Find != "draft" {
		t.Fatal("shared reading")
	}
	// Another saved window is another session, never the one that was shown.
	if next := s.restored(v); next.Session() == s.Session() || next.console.Detail.Epoch == c.Detail.Epoch || next.bodyVersion == s.bodyVersion {
		t.Fatal("a restored window kept the session")
	}
}

func TestOldWindowWithoutLogReading(t *testing.T) {
	s := Restore(Saved{Diagnostics: true, DiagnosticSource: "全部运行", DiagnosticFilter: "全部"})
	if !s.Open() || s.initialized || s.console.Source != "all" || s.Session() != 0 {
		t.Fatal(s.console)
	}
	if got := (&Engine{State: s}).Console(); got.Kind != "all" || got.Level != "all" || got.Detail.Section != "command" {
		t.Fatal(got)
	}
	if data, err := json.Marshal(State{}.Save()); err != nil || json.Unmarshal(data, new(Saved)) != nil {
		t.Fatal(err)
	}
}

func TestStateIsReplacedNotChanged(t *testing.T) {
	s := Restore(Saved{Diagnostics: true, Logs: SavedConsole{Present: true, DetailOpen: true, Query: "q", Reading: map[string]stdreader.ReadingState{"stdout": {Find: "a"}}}})
	before := s.Save()
	_ = s.Closed()
	_ = s.withReading("stdout", stdreader.ReadingState{Find: "b"})
	_ = s.withReading("stderr", stdreader.ReadingState{Find: "c"})
	_ = s.withoutRecords()
	_ = s.withoutReadings()
	_ = s.withPosition(stdwidgets.ListPosition{Row: 3}, false)
	_ = s.withConsole(logconsole.State{Query: "other"})
	if !reflect.DeepEqual(s.Save(), before) {
		t.Fatal("a change reached the state it started from")
	}
	if closed := s.Closed(); closed.Shown() || closed.Session() != s.Session()+1 || closed.Closed().Session() != closed.Session() || closed.Query() != "q" || closed.reading("stdout").Find != "a" {
		t.Fatal("closing lost the reading or its session")
	}
}
