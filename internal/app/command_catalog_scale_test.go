package app

import (
	"encoding/json"
	"fmt"
	"testing"
)

func commandValidationFixture(n int) *userCommandDefinition {
	d := &userCommandDefinition{ID: "user.observe", Version: 1, Name: "Observe", Kind: "composite"}
	for i := range n {
		d.Steps = append(d.Steps, definitionStep{ID: fmt.Sprintf("step%d", i), Command: "ui.state", Version: 1, Arguments: json.RawMessage(`{}`)})
	}
	return d
}

// Measure validation including diagnostics for omitted required arguments.
// No steps are executed.
func BenchmarkRepeatedSchemas(b *testing.B) {
	for _, name := range []string{"settings.edit", "commands.definition.step", "history.search", "ui.state", "collaboration.view"} {
		b.Run(name, func(b *testing.B) {
			d := commandValidationFixture(32)
			for i := range d.Steps {
				d.Steps[i].Command = name
			}
			cat := map[string]*userCommandDefinition{d.ID: d}
			b.ReportAllocs()
			for b.Loop() {
				_ = commandSchemas().Validate(d, cat)
			}
		})
	}
}

func BenchmarkCommandCatalogAccess(b *testing.B) {
	b.Run("public", func(b *testing.B) {
		a := stateScaleFixture("history", 1)
		b.ReportAllocs()
		for b.Loop() {
			if len(a.UICommands()) != commandObservationCount() {
				b.Fatal("incomplete commands")
			}
		}
	})
	b.Run("suggestions", func(b *testing.B) {
		a := stateScaleFixture("history", 1)
		b.ReportAllocs()
		for b.Loop() {
			if len(a.commandSuggestions("commands.open", "target").IDs) != commandObservationCount() {
				b.Fatal("incomplete options")
			}
		}
	})
	for _, n := range []int{1, 32} {
		b.Run(fmt.Sprintf("validate-%d", n), func(b *testing.B) {
			d := commandValidationFixture(n)
			catalog := map[string]*userCommandDefinition{d.ID: d}
			b.ReportAllocs()
			for b.Loop() {
				if issues := commandSchemas().Validate(d, catalog); len(issues) > 0 {
					b.Fatal(issues)
				}
			}
		})
	}
}

func TestCommandSummaryMatchesEveryRegisteredDefinition(t *testing.T) {
	a := navFixture()
	ids := a.commandSuggestions("commands.open", "target").IDs
	if len(ids) != commandObservationCount() {
		t.Fatal("incomplete palette choices")
	}
	for i := range commandObservationCount() {
		d := commandDefinitionAt(i)
		s := commandObservationDefinition(i)
		binding := commandBinding(d.handler)
		if !binding.Valid || formalCommandRoutes[d.handler].id != s.ID || s.query != binding.Query {
			t.Fatal("summary does not describe registered route", d.ID)
		}
		if ids[i] != d.ID || s.ID != d.ID || s.Title != d.Title || s.navigationWords != d.navigationWords ||
			s.availability != d.contract.availability || s.repository != d.repository || s.page != d.page || s.async != d.async || s.activityVisit != d.activityVisit {
			t.Fatal("incomplete command summary", d.ID)
		}
		if a.summaryDisabled(s, commandInput{}) != a.commandDisabled(d) {
			t.Fatal("different availability", d.ID)
		}
	}
	ids[0] = "overwritten"
	if got := a.commandSuggestions("commands.form", "target").IDs; got[0] != commandObservationDefinition(0).ID {
		t.Fatal("shared writable candidate list")
	}
}
