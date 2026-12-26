package app

import (
	"encoding/json"
	"reflect"
	"testing"
	"xggit/internal/feature/palette"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/cmdexec"
)

func TestDefinitionSourceEditPublishesDetachedTextAndAssociatedReading(t *testing.T) {
	a, _, _ := definitionFixture(t)
	d := createDefinition(t, a, "preset")
	live := a.definitionText(d)
	readingBefore := palette.ReadingValue(d.Reading)
	readingBefore.FindOpen = true
	readingBefore.Find = "steps"
	installDefinitionReadingForTest(a, d.ID, readingBefore)
	d = a.commands.definitions.Draft(d.ID)
	mount, err := a.readerMount(cmdexec.Args{Scope: "definition", Source: d.ID, Target: "source"})
	if err != nil {
		t.Fatal(err)
	}
	source := "{\n  \"name\": \"edited\",\n  \"steps\": [{\"command\": \"ui.state\"}]\n}"
	reading := definitionReadingForTest(a, d.ID)
	reading.Selections = []editor.Selection{{Anchor: len(source), Head: len(source)}}
	reading.Folds = [][2]int{{0, 3}}
	raw, _ := json.Marshal(definitionSourceReading{Identity: mount.identity, Reading: reading})
	result := auxiliaryRun(t, a, "commands.definition.draft", cmdexec.Args{Target: d.ID, ProjectionToken: a.definitionDraftToken(d), Fields: []cmdexec.FormField{{Name: "source", Value: source}, {Name: "reading", Value: string(raw)}}})
	actual := a.commands.definitions.Draft(d.ID)
	if palette.Source(actual) != source || actual.Name != "edited" || live.index.String() != source || !reflect.DeepEqual(definitionReadingForTest(a, d.ID), reading) || !reflect.DeepEqual(actual.Reading, &reading) || len(presentationFacts(result, "definition.draft.applied")) != 1 {
		t.Fatal("source and reading were not one actual publication", result.Status, result.Receipts)
	}
	reading.Selections[0].Head = 0
	if actual.Reading.Selections[0].Head != len(source) {
		t.Fatal("source edit borrowed native reading")
	}
}

func TestDefinitionSourceEditRejectsForeignReadingAndMissingSourceContract(t *testing.T) {
	for _, mode := range []string{"identity", "token", "target", "unchanged", "find", "selection", "fold", "unknown", "reading-only"} {
		t.Run(mode, func(t *testing.T) {
			a, _, _ := definitionFixture(t)
			d := createDefinition(t, a, "preset")
			a.definitionText(d)
			mount, err := a.readerMount(cmdexec.Args{Scope: "definition", Source: d.ID, Target: "source"})
			if err != nil {
				t.Fatal(err)
			}
			source := palette.Source(d) + "\n"
			value := definitionSourceReading{Identity: mount.identity, Reading: mount.reading}
			target, token := d.ID, a.definitionDraftToken(d)
			switch mode {
			case "identity":
				value.Identity = "foreign"
			case "token":
				token = ""
			case "target":
				target = ""
			case "unchanged":
				source = palette.Source(d)
			case "find":
				value.Reading.Find = "unpublished query"
			case "selection":
				value.Reading.Selections = []editor.Selection{{Head: len(source) + 1}}
			case "fold":
				value.Reading.Folds = [][2]int{{0, 10000}}
			}
			raw, _ := json.Marshal(value)
			if mode == "unknown" {
				raw = append([]byte(`{"Unknown":true,`), raw[1:]...)
			}
			fields := []cmdexec.FormField{{Name: "source", Value: source}, {Name: "reading", Value: string(raw)}}
			if mode == "reading-only" {
				fields = fields[1:]
			}
			before := a.commands.definitions.snapshotDrafts()
			result := a.ExecuteUICommand(a.pageExportRequest("commands.definition.draft", cmdexec.Args{Target: target, ProjectionToken: token, Fields: fields}))
			if result.Status != "rejected" || !reflect.DeepEqual(before, a.commands.definitions.snapshotDrafts()) {
				t.Fatal("native payload crossed its original edit contract", result.Status, result.Error)
			}
		})
	}
}
