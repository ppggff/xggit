package app

import (
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/commandui"
	"xggit/internal/commandview"
	"xggit/internal/feature/palette"
)

func projectedCommandFrame(a *App, library bool) commandFrame {
	var frame commandFrame
	_ = ui.NewTester(func(c *ui.Context) { frame = a.commandProjection(c, library) }, 1000, 700)
	return frame
}
func emptyCommandReport(f commandFrame) commandui.Report {
	v := f.model.Values()
	return commandui.Report{PanelReading: v.Panel.Reading, ListReading: v.Library.List, DetailReading: v.Library.Details}
}
func TestCommandUIExecuteClickCannotAdoptSameIDReplacementPage(t *testing.T) {
	a, p, _ := readingFixture(t)
	auxiliaryRun(t, a, "commands.open", cmdexec.Args{Target: "history.search"})
	tt := ui.NewTester(a.commandPanelView, 1000, 700)
	bounds, ok := tt.Find("执行命令")
	if !ok {
		t.Fatal("execute missing")
	}
	original := a.commandPanelProjectionToken()
	tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	replacement := *p
	replacement.commandInstance++
	s := a.current()
	for i, page := range s.pages.All() {
		if page == p {
			s.pages.Replace(i, &replacement)
		}
	}
	if a.commandPanelProjectionToken() == original {
		t.Fatal("same ID replacement retained command incarnation")
	}
	roots := len(a.commands.order)
	tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	settleKeyboard(tt)
	if len(a.commands.order) != roots {
		t.Fatal("old execute click executed replacement page", a.commands.order[roots:])
	}
}
func TestCommandUIPendingLibraryCloseAndOldSourceCannotAdoptNewScene(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	tt := ui.NewTester(a.commandLibraryView, 1000, 700)
	frame := projectedCommandFrame(a, true)
	bounds, ok := tt.Find("关闭命令库")
	if !ok {
		t.Fatal("close missing")
	}
	tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	auxiliaryRun(t, a, "panel.close", cmdexec.Args{Panel: "command-library"})
	auxiliaryRun(t, a, "commands.library.open", cmdexec.Args{Target: d.ID})
	roots := len(a.commands.order)
	tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	settleKeyboard(tt)
	report := emptyCommandReport(frame)
	report.HasBody = true
	report.Body = commandui.BodyReading{Identity: frame.model.Values().Source.Identity, Text: "late", Edited: true}
	if a.consumeCommandReport(frame, report) == nil || !a.commands.library.Open() || len(a.commands.order) != roots {
		t.Fatal("old library input adopted reopened scene")
	}
}
func TestCommandUISaveFailureRetainsActualSourceAndReading(t *testing.T) {
	a, _, dir := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	tt := ui.NewTester(a.commandLibraryView, 1000, 700)
	if err := tt.Click("命令定义 JSON"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	source := `{"name":"accepted input","steps":[{"command":"ui.state"}]}`
	tt.Type(source)
	settleKeyboard(tt)
	before := a.commands.definitions.snapshotDrafts()
	count := len(a.commands.order)
	if err := os.Mkdir(filepath.Join(dir, "definitions.json"), 0700); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyS)
	settleKeyboard(tt)
	if len(a.commands.order) != count+1 || !reflect.DeepEqual(before, a.commands.definitions.snapshotDrafts()) || a.commands.definitions.EntryCount() != 0 {
		t.Fatal("failed save lost input or installed value", a.error)
	}
	result := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	if result.Status != "failed" || len(presentationFacts(result, "definition.saved")) != 0 {
		t.Fatal("failed save invented success", result.Status, result.Error)
	}
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}}
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: defaults(), resume: &workspaceRuntime{panels: &saved.Panels, inputs: saved.Inputs}}
	b.restorePanels()
	restored := b.commands.definitions.Draft(d.ID)
	if restored == nil || palette.Source(restored) != source || len(b.commands.order) != 0 || !reflect.DeepEqual(restored.Reading, before.Drafts[d.ID].Reading) {
		t.Fatal("restore replayed or lost failed-save source")
	}
}
func TestCommandUIOversizeEditRollsBackPrivateBodyOnce(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	tt := ui.NewTester(a.commandLibraryView, 1000, 700)
	original := a.definitionText(d).index.String()
	if err := tt.Click("命令定义 JSON"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.SetClipboard(strings.Repeat("x", palette.SourceBytes+1))
	tt.Key(ui.Cmd, ui.KeyV)
	settleKeyboard(tt)
	count := len(a.commands.order)
	settleKeyboard(tt)
	reading, ok := a.commandNativeBody("definition")
	if !ok || reading.Text != original || a.commands.definitions.texts[d.ID].index.String() != original || len(a.commands.order) != count {
		t.Fatal("rejected edit leaked or resubmitted", ok, len(reading.Text), a.error)
	}
}
func TestCommandNativePoseCannotPublishBusinessReadingAndDoesNotInvalidateDraft(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	tt := ui.NewTester(a.commandLibraryView, 1000, 700)
	if err := tt.Click("命令定义 JSON"); err != nil {
		t.Fatal(err)
	}
	before := a.definitionDraftToken(d)
	tt.Key(0, ui.KeyRight)
	settleKeyboard(tt)
	if a.definitionDraftToken(a.commands.definitions.Draft(d.ID)) != before {
		t.Fatal("native selection changed business draft identity")
	}
	frame := projectedCommandFrame(a, true)
	body := frame.model.Values().Source
	report := emptyCommandReport(frame)
	report.HasBody = true
	report.Body = commandui.BodyReading{Identity: body.Identity, Lifetime: body.Lifetime, ReadingVersion: body.ReadingVersion, Text: body.Text, Reading: body.Reading}
	report.Body.Reading.Find = "hidden query"
	roots := len(a.commands.order)
	if a.consumeCommandReport(frame, report) == nil || len(a.commands.order) != roots || definitionReadingForTest(a, d.ID).Find != "" {
		t.Fatal("native pose bypassed semantic find")
	}
}
func TestCommandUITemplateOpenHasOneSemanticRoot(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	tt := ui.NewTester(a.commandLibraryView, 1000, 700)
	roots := len(a.commands.order)
	if err := tt.Click("插入命令模板"); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	if len(a.commands.order) != roots+1 || a.commands.definitions.Editing() != d.ID || a.commands.library.Selected() != "ui.state" || a.commands.library.Source() != "builtin" {
		t.Fatal("template intent fragmented or lost target")
	}
	result := mustUICommandResult(t, a, a.commands.order[roots])
	if result.CommandID != "commands.library.open" || result.Status != "completed" {
		t.Fatal(result)
	}
}
func TestCommandUIOwnFieldPrefixExecutesAcceptedFormOnce(t *testing.T) {
	a, _, _ := definitionFixture(t)
	auxiliaryRun(t, a, "commands.open", cmdexec.Args{Target: "commands.library.open"})
	frame := projectedCommandFrame(a, false)
	v := frame.model.Values()
	report := emptyCommandReport(frame)
	report.Actions = []commandui.Action{{Kind: commandview.EditField, Scene: v.Panel.Scene, Token: v.Panel.Token, Target: v.Panel.CommandID, Name: "query", Value: "history", Source: "button"}, {Kind: commandview.Execute, Scene: v.Panel.Scene, Token: v.Panel.Token, Target: v.Panel.CommandID, Source: "button"}}
	roots := len(a.commands.order)
	if err := a.consumeCommandReport(frame, report); err != nil {
		t.Fatal(err)
	}
	if len(a.commands.order) != roots+2 || !a.commands.library.Open() || a.commands.library.Query() != "history" || a.commands.panel.Open() {
		t.Fatal("own prefix failed or executed stale arguments", a.error, len(a.commands.order)-roots, a.commands.library.Open(), a.commands.library.Query(), a.commands.panel.Open(), a.commands.panel.result.Status, a.commands.panel.result.Error)
	}
}

func TestCommandUICompositionKeepsNativeDraftAndDefersSaveShortcut(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	tt := ui.NewTester(a.commandLibraryView, 1000, 700)
	if err := tt.Click("命令定义 JSON"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Compose("未提交", 3)
	roots := len(a.commands.order)
	tt.Key(ui.Cmd, ui.KeyS)
	settleKeyboard(tt)
	if len(a.commands.order) != roots || a.commands.definitions.EntryCount() != 0 {
		t.Fatal("IME save shortcut escaped native composition", a.error)
	}
	tt.Type("完成")
	settleKeyboard(tt)
	if actual := a.commands.definitions.Draft(d.ID).Source; actual == nil || !strings.Contains(*actual, "完成") {
		t.Fatal("IME commit lost native text", actual, a.error)
	}
}
func TestCommandUIExecuteClickDoesNotRefreshChangedSemanticContext(t *testing.T) {
	a, _, _ := readingFixture(t)
	auxiliaryRun(t, a, "commands.open", cmdexec.Args{Target: "history.search"})
	tt := ui.NewTester(a.commandPanelView, 1000, 700)
	bounds, ok := tt.Find("执行命令")
	if !ok {
		t.Fatal("execute missing")
	}
	tt.Press(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	a.prefs.Wrap = !a.prefs.Wrap
	roots := len(a.commands.order)
	tt.Release(bounds.X+bounds.W/2, bounds.Y+bounds.H/2)
	settleKeyboard(tt)
	if len(a.commands.order) != roots {
		t.Fatal("old execute refreshed its Expected context")
	}
}

func TestCommandUINativeFoldsPublishOneActualReaderFact(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	setDefinitionSource(t, a, d.ID, "{\n  \"name\":\"fold\",\n  \"steps\":[{\"command\":\"ui.state\"}]\n}")
	frame := projectedCommandFrame(a, true)
	body := frame.model.Values().Source
	report := emptyCommandReport(frame)
	report.HasBody = true
	report.Body = commandui.BodyReading{Identity: body.Identity, Lifetime: body.Lifetime, ReadingVersion: body.ReadingVersion, Text: body.Text, Reading: body.Reading}
	report.Body.Reading.Folds = [][2]int{{0, 3}}
	roots := len(a.commands.order)
	if err := a.consumeCommandReport(frame, report); err != nil {
		t.Fatal(err)
	}
	actual := definitionReadingForTest(a, d.ID)
	result := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	if len(a.commands.order) != roots+1 || result.CommandID != "reader.control" || len(presentationFacts(result, "reader.changed")) != 1 || !reflect.DeepEqual(actual.Folds, report.Body.Reading.Folds) {
		t.Fatal("native gutter bypassed actual reading command", result.Status, actual.Folds)
	}
	for _, folds := range []string{"null", "[null]", "[[0,9999]]", "[[0,3],[0,3]]", "[[0,2,3]]"} {
		mount, _, err := a.commandBodyBinding("definition")
		if err != nil {
			t.Fatal(err)
		}
		before := definitionReadingForTest(a, d.ID)
		failed := a.ExecuteUICommand(a.pageExportRequest("reader.control", cmdexec.Args{Scope: "definition", Source: d.ID, Target: "source", Mode: "folds.set", ProjectionToken: mount.identity, Folds: folds}))
		if failed.Status != "rejected" || !reflect.DeepEqual(before, definitionReadingForTest(a, d.ID)) {
			t.Fatal("invalid fold set changed original reader", folds, failed.Status)
		}
	}
}
func TestCommandUIProjectionDoesNotNormalizeUneditedCRLFSource(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	source := "{\r\n  \"name\":\"original\",\r\n  \"steps\":[{\"command\":\"ui.state\"}]\r\n}"
	setDefinitionSource(t, a, d.ID, source)
	roots := len(a.commands.order)
	tt := ui.NewTester(a.commandLibraryView, 1000, 700)
	settleKeyboard(tt)
	mount, _ := a.readerMount(cmdexec.Args{Scope: "definition", Source: d.ID, Target: "source"})
	identity := mount.identity
	for range 4 {
		tt.Frame()
		a.UIState()
	}
	again, _ := a.readerMount(cmdexec.Args{Scope: "definition", Source: d.ID, Target: "source"})
	if again.identity != identity {
		t.Fatal("unchanged CRLF source recreated its content generation")
	}
	if palette.Source(a.commands.definitions.Draft(d.ID)) != source || len(a.commands.order) != roots {
		t.Fatal("rendering normalized and published an unedited source")
	}
}
