package palette

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/commandui"
	"xggit/internal/commandview"
	"xggit/internal/stdreader"
)

func TestMenuDeliveryChecksAvailabilityOfTheSelectedItem(t *testing.T) {
	frame := ReportTargets{Panel: commandview.Panel{ChoiceToken: "menu", Commands: []commandview.Choice{{ID: "a", Label: "Open · a"}}}}
	live := ReportTargets{Panel: frame.Panel, Choices: CommandList{Builtins: [][4]string{{"a", "Open", "action", ""}, {"b", "Other", "action", "busy"}}}}
	report := commandui.Report{Actions: []commandui.Action{{Kind: commandview.SelectCommand, Token: "menu", Value: "a"}}}
	if !frame.Current(&live, &report) {
		t.Fatal("unrelated command invalidated the menu")
	}
	live.Choices.Builtins[0][3] = "busy"
	if frame.Current(&live, &report) {
		t.Fatal("availability of the chosen command changed")
	}
	live.Choices.Builtins = nil
	if frame.Current(&live, &report) {
		t.Fatal("selected command disappeared")
	}
}

func TestPanelActionsRequireTheirOriginalObjects(t *testing.T) {
	base := ReportTargets{Panel: commandview.Panel{Scene: "scene", ChoiceToken: "choice", Token: "form", ExecuteToken: "request", ResultToken: "result", SequenceID: "run", SequenceRunning: true}}
	report := commandui.Report{Actions: []commandui.Action{
		{Kind: commandview.EditField, Token: "form"},
		{Kind: commandview.Execute, Token: "request"},
	}}
	if !base.Current(&base, &report) {
		t.Fatal("lost actions from the original form")
	}
	report.Actions[1].Token = "other"
	if base.Current(&base, &report) {
		t.Fatal("mixed frames were accepted")
	}
	current := base
	current.Panel.ResultToken = "new"
	current.Panel.SequenceRunning = false
	if !base.Accepts(&current, commandview.SelectCommand) || !base.Accepts(&current, commandview.Execute) ||
		base.Accepts(&current, commandview.CopyResult) || base.Accepts(&current, commandview.CancelSequence) ||
		base.Current(&current, &commandui.Report{HasBody: true}) {
		t.Fatal("new output or finished sequence invalidated the wrong actions")
	}
	current.Panel.Token = "edited"
	if base.Current(&current, &commandui.Report{Inputs: []commandui.Input{{}}}) ||
		base.Accepts(&current, commandview.LibrarySelect) || base.Accepts(&current, 0) {
		t.Fatal("old inputs or unbound action accepted")
	}
	book := ReportTargets{Library: "book"}
	if !book.Current(&book, &commandui.Report{}) || book.Current(&current, &commandui.Report{}) ||
		!book.Accepts(&book, commandview.LibrarySelect) || book.Accepts(&current, commandview.EditField) {
		t.Fatal("library version was ignored")
	}
}

func TestReportRoutesOnlyCapturedActions(t *testing.T) {
	v := commandview.Values{
		Panel:      commandview.Panel{CommandID: "one", HasResult: true, Commands: []commandview.Choice{{ID: "one"}}, Fields: []commandview.Field{{Name: "query"}}, SequenceRunning: true, SequenceID: "seq", OutputLimited: true, OutputToken: "out"},
		Library:    commandview.Library{Rows: []commandview.Row{{ID: "row"}}, Selected: "row", Revision: "3", CanInsert: true},
		Definition: commandview.Definition{ID: "def", Token: "original"},
		Source:     commandview.Body{Loaded: true, Identity: "body", Lifetime: "editor", Source: "def", FindKey: "find", GoToKey: "line"},
	}
	c := ActionContext{Expected: "frame", DraftToken: "accepted", ReaderIdentity: "current", Scope: "definition", Request: "request", ExecutionID: "one", FormToken: func() string { return "current-form" }}
	check := func(a commandui.Action, want string) Submission {
		t.Helper()
		if c.Library {
			a.DraftToken = "original"
		}
		if a.Source == "" {
			a.Source = "button"
		}
		s, err := c.Plan(&v, a)
		if want == "fail" {
			if err == nil {
				t.Fatal("accepted stale action", a)
			}
			return s
		}
		if err != nil || s.ID != want || want != "" && !json.Valid(s.Arguments) {
			t.Fatal(a, s, err)
		}
		return s
	}
	for _, tc := range []struct {
		k  commandview.ActionKind
		id string
	}{
		{commandview.ClosePanel, "panel.close"}, {commandview.OpenPanel, "commands.open"}, {commandview.OpenNavigator, "navigation.open"}, {commandview.OpenLibrary, "commands.library.open"},
		{commandview.CopyResult, "clipboard.copy"}, {commandview.SelectCommand, "commands.form"}, {commandview.ExpandOutput, "commands.output"},
		{commandview.LibraryFilter, "fail"}, {commandview.LibrarySelect, "fail"}, {commandview.OpenForm, "fail"}, {commandview.NewDefinition, "fail"}, {commandview.EditDefinition, "fail"}, {commandview.ArchiveDefinition, "fail"}, {commandview.EditorAction, "fail"}, {commandview.ReaderAction, "fail"}, {commandview.ActionKind(255), "fail"},
	} {
		check(commandui.Action{Kind: tc.k, Value: "one"}, tc.id)
	}
	if !check(commandui.Action{Kind: commandview.QueryState}, "").Query || !check(commandui.Action{Kind: commandview.Execute, Target: "one"}, "").Execute {
		t.Fatal("lost query or captured execution")
	}
	a := commandui.Action{Kind: commandview.EditField, Target: "one", Name: "query", Value: "text"}
	p := check(a, "commands.form")
	if !p.Continue || !p.FormEdit || !strings.Contains(string(p.Arguments), "current-form") {
		t.Fatal(p)
	}
	a.Target = "wrong"
	check(a, "fail")
	if !check(commandui.Action{Kind: commandview.CancelSequence, Target: "seq"}, "commands.sequence.cancel").Cancel {
		t.Fatal("no cancel")
	}
	check(commandui.Action{Kind: commandview.CancelSequence, Target: "other"}, "fail")
	check(commandui.Action{Kind: commandview.OpenNavigator, Identity: "stale"}, "fail")
	check(commandui.Action{Kind: commandview.OpenNavigator, Source: "hidden"}, "fail")
	check(commandui.Action{Kind: commandview.SelectCommand, Value: "missing"}, "fail")
	check(commandui.Action{Kind: commandview.Execute, Target: "other"}, "fail")
	keys := InputKeys(false, &v, &v.Output)
	if !keys["commands/argument/query"] || keys["command-library/query"] {
		t.Fatal(keys)
	}
	c.Library = true
	if _, err := c.Plan(&v, commandui.Action{Kind: commandview.OpenPanel, Source: "button"}); err == nil {
		t.Fatal("wrong draft accepted")
	}
	for _, tc := range []struct {
		k  commandview.ActionKind
		id string
	}{
		{commandview.CloseLibrary, "panel.close"}, {commandview.LibraryFilter, "commands.library.filter"}, {commandview.LibrarySelect, "commands.library.select"}, {commandview.OpenForm, "commands.open"},
		{commandview.NewDefinition, "commands.definition.new"}, {commandview.EditDefinition, "commands.definition.edit"}, {commandview.ArchiveDefinition, "commands.definition.archive"},
		{commandview.SaveDefinition, "commands.definition.save"}, {commandview.DiscardDefinition, "commands.definition.discard"}, {commandview.OpenTemplates, "commands.library.open"},
		{commandview.CopyResult, "fail"}, {commandview.QueryState, "fail"}, {commandview.ExpandOutput, "fail"},
	} {
		check(commandui.Action{Kind: tc.k, Target: "row", Name: "query"}, tc.id)
	}
	keys = InputKeys(true, &v, &v.Source)
	if !keys["command-library/query"] || !keys["line"] || !keys["find"] {
		t.Fatal(keys)
	}
	a = commandui.Action{Kind: commandview.EditorAction, Mode: "insert", Target: "row", Name: "line", Value: "4"}
	if p := check(a, "commands.definition.editor"); !strings.Contains(string(p.Arguments), "accepted") {
		t.Fatal(p)
	}
	a.Target = "other"
	check(a, "fail")
	a = commandui.Action{Kind: commandview.ReaderAction, Identity: "body", Lifetime: "editor", Reader: commandui.ReaderIntent{Mode: "find.edit", Option: "regexp", Enabled: true, Direction: "down", HasLine: true, Line: "2", HasQuery: true, Query: "term"}}
	if p := check(a, "reader.control"); !p.Continue || !strings.Contains(string(p.Arguments), "current") {
		t.Fatal(p)
	}
	a.Reader.Option = "unknown"
	check(a, "fail")
}
func TestNativeDraftFieldAndFoldEditsRetainTheirOriginalValues(t *testing.T) {
	if v, ok := ChangedFolds(nil, nil); ok || v != "" {
		t.Fatal(v)
	}
	if v, ok := ChangedFolds([][2]int{{0, 3}}, nil); !ok || v != "[]" {
		t.Fatal(v)
	}
	fields, err := SourceFields("immutable", "text", stdreader.ReadingState{Y: 2})
	if err != nil || len(fields) != 2 || fields[0].Name != "source" || fields[0].Value != "text" || !strings.Contains(fields[1].Value, "immutable") {
		t.Fatal(fields, err)
	}
	if _, err := SourceFields("id", "text", stdreader.ReadingState{Y: math.NaN()}); err == nil {
		t.Fatal("non-finite edit")
	}
	if SourceResult(cmdexec.Result{Status: "completed"}) != nil || SourceResult(cmdexec.Result{Status: "accepted"}) == nil || SourceResult(cmdexec.Result{Error: &cmdkernel.Error{Message: "failed"}}).Error() != "failed" {
		t.Fatal("incomplete edit accepted")
	}
}
