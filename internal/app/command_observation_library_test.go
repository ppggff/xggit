package app

import (
	"reflect"
	"slices"
	"testing"
)

func commandObservationFixture() *App {
	a := stateScaleFixture("history", 1)
	entries := []definitionEntry{
		{ID: "user.live", Name: "Live", Kind: "preset", Record: &userCommandDefinition{Version: 1, Revision: 2, ID: "user.live", Kind: "preset", Name: "Live"}},
		{ID: "user.saved", Name: "Saved", Kind: "composite", Record: &userCommandDefinition{Version: 1, ID: "user.saved", Kind: "composite", Name: "Saved", Archived: true}},
		{ID: "user.old", Name: "Older", Kind: "opaque", Issues: []definitionIssue{{Message: "不可用"}}},
	}
	a.commands.definitions.Book = a.commands.definitions.WithEntries(entries)
	drafts := map[string]*definitionDraft{
		"user.live":  {ID: "user.live", Name: "新名", Kind: "preset"},
		"user.saved": {ID: "user.saved", Name: "Ignored", Kind: "composite"},
		"user.new":   {ID: "user.new", Name: "   ", Kind: "composite"},
	}
	a.commands.definitions.Book = a.commands.definitions.WithDrafts(drafts)
	return a
}

func TestCommandObservationPreservesUserDefinitionsDraftsAndFilters(t *testing.T) {
	a := commandObservationFixture()
	for _, language := range []string{"zh-Hans", "en"} {
		a.prefs.Language = language
		for _, tc := range []struct {
			source, kind, query string
			want                []string
		}{
			{"user", "all", "", []string{"user.live", "user.new", "user.old"}},
			{"user", "preset", " uSeR.LiVe\t新名 ", []string{"user.live"}},
			{"user", "all", "ignored", []string{}},
			{"archived", "all", "saved", []string{"user.saved"}},
			{"user", "composite", "  ", []string{"user.new"}},
			{"all", "all", "user.old", []string{"user.old"}},
			{"builtin", "query", "ui.state", []string{"ui.state"}},
		} {
			p := &a.commands.library
			*p = p.WithFilter(tc.source, tc.kind, tc.query).WithSelected("user.saved")
			fields := a.commandObservationSpecs()
			got := a.commandLibraryStateFrom(fields)
			if got.SelectedMissing || got.Total != len(fields.builtins)+4 || !reflect.DeepEqual(got.Matching, tc.want) {
				t.Fatalf("%s %s %q total=%d, matching=%v", language, tc.source, tc.query, got.Total, got.Matching)
			}
			full := a.UIState()
			if len(fields.users) != 3 || !reflect.DeepEqual(fields.users, full.Commands[len(fields.builtins):]) || !reflect.DeepEqual(got, full.CommandLibrary) || a.uiStateToken() != full.Token {
				t.Fatal("public command state, drafts or compact fingerprint diverged")
			}
			if slices.ContainsFunc(full.Commands, func(s UICommandSpec) bool { return s.Definition.Origin == "draft" }) {
				t.Fatal("library draft leaked into executable catalog")
			}
		}
	}
	// A definition revision and a draft edit both matter even with a filter
	// that hides them. Neither is allowed to change the other.
	prev := a.uiStateToken()
	entries := a.commands.definitions.Entries()
	entries[0].Record.Revision++
	a.commands.definitions.Book = a.commands.definitions.WithEntries(entries)
	if a.uiStateToken() == prev {
		t.Fatal("user definition ignored")
	}
	prev = a.uiStateToken()
	drafts := a.commands.definitions.Save()
	drafts.Drafts["user.live"].Name = "Updated"
	a.commands.definitions.Book = a.commands.definitions.WithDrafts(drafts.Drafts)
	if a.uiStateToken() == prev || a.commands.definitions.Entries()[0].Name != "Live" {
		t.Fatal("hidden draft lost or published")
	}
}

func BenchmarkCommandObservationLibrary(b *testing.B) {
	for _, tc := range []struct{ name, query string }{
		{"all", ""}, {"filtered", "history search"},
	} {
		b.Run(tc.name, func(b *testing.B) {
			a := commandObservationFixture()
			a.commands.library = a.commands.library.WithQuery(tc.query)
			initial := a.uiStateToken()
			b.ReportAllocs()
			for b.Loop() {
				if a.uiStateToken() != initial {
					b.Fatal("changed command state")
				}
			}
		})
	}
}
