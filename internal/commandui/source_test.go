package commandui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/commandview"
)

func sourceComponentFixture(t *testing.T) (*Runtime, *commandview.Values, *Report, *ui.Tester) {
	t.Helper()
	r := New()
	v := &commandview.Values{
		LiveBodies: []string{"editor-1"},
		Library:    commandview.Library{Scene: "scene", Token: "library-1", Open: true, Selected: "user.one", QueryLifetime: "query"},
		Definition: commandview.Definition{ID: "user.one", Token: "draft-1", Visible: true},
		Source:     commandview.Body{Identity: "body-1", Lifetime: "editor-1", Source: "user.one", Text: "{}", Label: "命令定义 JSON", FontFamily: "monospace", FontSize: 12, TabSize: 4, Loaded: true, ReadingVersion: 1},
	}
	var report Report
	tt := ui.NewTester(func(c *ui.Context) {
		prior := report.Actions
		report = r.Library(c, commandview.New(*v, nil, nil))
		report.Actions = append(prior, report.Actions...)
	}, 1000, 700)
	if err := tt.Click("命令定义 JSON"); err != nil {
		t.Fatal(err)
	}
	return r, v, &report, tt
}

func TestPrivateSourceEditorKeepsNativeUndoAfterAcceptedPublication(t *testing.T) {
	r, values, report, tt := sourceComponentFixture(t)
	tt.Key(ui.Cmd, ui.KeyA)
	source := "{\n  \"name\": \"unsubmitted\",\n  \"steps\": ["
	tt.Type(source)
	if !report.HasBody || !report.Body.Edited || report.Body.Text != source || values.Source.Text != "{}" {
		t.Fatal("native input mutated its projection or was lost", report.Body)
	}
	before := report.Body
	if !r.SourceOutcome(commandview.SourceOutcome{Scene: "scene", Lifetime: before.Lifetime, BeforeIdentity: before.Identity, Identity: "body-2", InputVersion: before.InputVersion, Candidate: source, Text: source, ReadingVersion: 2, DraftToken: "draft-2", LibraryToken: "library-2", Accepted: true}) {
		t.Fatal("exact source result could not acknowledge private buffer")
	}
	values.Source.Text, values.Source.Identity = source, "body-2"
	values.Source.ReadingVersion = 2
	values.Source.Reading = before.Reading
	values.Definition.Token, values.Library.Token = "draft-2", "library-2"
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyS)
	if len(report.Actions) != 1 || report.Actions[0].Kind != commandview.SaveDefinition || report.Actions[0].DraftToken != "draft-2" || report.Actions[0].Identity != "body-2" {
		t.Fatal("save did not use its accepted edit identity", report.Actions)
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if report.Body.Text == source || !report.Body.Edited {
		t.Fatal("accepted text reset native edit undo", report.Body)
	}
}

func TestSourceOutcomeRejectsLateInputGenerationEvenWhenTextReturns(t *testing.T) {
	r, _, report, tt := sourceComponentFixture(t)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("candidate")
	before := report.Body
	tt.Key(ui.Cmd, ui.KeyA)
	tt.SetClipboard("different")
	tt.Key(ui.Cmd, ui.KeyV)
	tt.Key(ui.Cmd, ui.KeyZ)
	if report.Body.Text != before.Text || report.Body.InputVersion == before.InputVersion {
		t.Fatal("fixture did not produce a newer equal-text edit", before, report.Body)
	}
	if r.SourceOutcome(commandview.SourceOutcome{Scene: "scene", Lifetime: before.Lifetime, BeforeIdentity: before.Identity, Identity: "body-2", InputVersion: before.InputVersion, Candidate: before.Text, Text: before.Text, Accepted: true}) {
		t.Fatal("late source result adopted another native input generation")
	}
}

func TestPrivateSourceNativeOwnsJSONLanguageGutterAndFolding(t *testing.T) {
	runtime, _, _, _ := sourceComponentFixture(t)
	ed := runtime.library.readers["editor-1"].editor
	if ed.ReadOnly || ed.Buffer.Language() == nil || ed.Buffer.Language().Name != "JSON" || ed.LineNumbers != editor.LineNumbersOn || ed.NoFolding {
		t.Fatal("actual private source component lost its JSON editing options")
	}
}

func TestPrivateSourceExternalReplacementRetainsNativeUndo(t *testing.T) {
	r, values, report, tt := sourceComponentFixture(t)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("accepted user text")
	before := report.Body
	if !r.SourceOutcome(commandview.SourceOutcome{Scene: "scene", Lifetime: before.Lifetime, BeforeIdentity: before.Identity, Identity: "body-2", InputVersion: before.InputVersion, Candidate: before.Text, Text: before.Text, ReadingVersion: 2, Accepted: true}) {
		t.Fatal("own input acknowledgement failed")
	}
	values.Source.Text, values.Source.Identity = "external text", "body-3"
	values.Source.ReadingVersion = 3
	tt.Frame()
	if !tt.Focused("命令定义 JSON") {
		t.Fatal("pure native focus did not follow replacement")
	}
	tt.Key(ui.Cmd, ui.KeyZ)
	if report.Body.Text != "accepted user text" || !report.Body.Edited {
		t.Fatal("external replacement lost native undo", report.Body.Text)
	}
}
