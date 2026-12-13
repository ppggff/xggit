package app

import (
	"reflect"
	"strings"
	"testing"
)

func TestCommandListChoicesMatchPublicCatalogAndKeepDraftsPrivate(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := commandObservationFixture()
	a.commands.panel.id = "history.search"
	a.commands.panel.open = true
	a.commands.library.selected = "settings.edit"
	a.commands.library.open = true
	for _, language := range []string{"zh-Hans", "en"} {
		a.prefs.Language = language
		a.refreshTheme()
		panel := projectedCommandFrame(a, false).model.Values().Panel
		commands := a.UICommands()
		if len(panel.Commands) != len(commands) || len(commands) == 0 {
			t.Fatal("command list lost rows")
		}
		for i, s := range commands {
			want := s.Title + " · " + s.ID
			if s.Disabled != "" {
				want += " · " + s.Disabled
			}
			if got := panel.Commands[i]; got.ID != s.ID || got.Label != want {
				t.Fatal("command choice changed", i, got.ID)
			}
		}
		byID := a.libraryCommandsByID(commands)
		for _, filter := range []struct{ source, query string }{
			{"all", ""}, {"user", ""}, {"archived", "saved"}, {"builtin", "history search"}, {"all", "no-match-xyz"},
		} {
			a.commands.library.source = filter.source
			a.commands.library.query = filter.query
			state := a.commandLibraryState()
			lib := projectedCommandFrame(a, true).model.Values().Library
			if len(lib.Rows) != len(state.Matching) || lib.Token != state.Token || lib.Title != byID["settings.edit"].Title || lib.Subtitle != "settings.edit" {
				t.Fatal("lost filtered rows or selected details")
			}
			for i, r := range lib.Rows {
				spec, ok := byID[state.Matching[i]]
				if !ok || r.ID != spec.ID || r.Title != spec.Title || r.Label != spec.Title+" · "+spec.ID {
					t.Fatal("display and effective definition disagree", r.ID)
				}
			}
			info := commandParameterInformation(byID["settings.edit"].Parameters, 0)
			if len(info) == 0 || len(lib.Information) < len(info) || !reflect.DeepEqual(lib.Information[len(lib.Information)-len(info):], info) {
				t.Fatal("nested fields are missing or untranslated")
			}
		}
	}
}

func TestNavigatorCommandLabelsKeepOwnerAndCanonicalSearchTerms(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := commandObservationFixture()
	a.prefs.Language = "en"
	commands := map[string]navCandidate{}
	items, _ := a.collectNavigatorSources(navigatorSavedOnly)
	for _, c := range items {
		if c.Kind == "command" {
			commands[c.Command] = c
		}
	}
	if _, ok := commands["ui.commands"]; ok {
		t.Fatal("internal catalog query offered as a command")
	}
	if _, ok := commands["user.new"]; ok {
		t.Fatal("unsaved draft made executable")
	}
	for target, id := range map[string]string{"history.search": "history.search", "settings": "settings.open", "user.saved": "user.saved"} {
		item, ok := commands[target]
		if !ok {
			t.Fatal("missing command", target)
		}
		d, _ := findCommand(id)
		if (item.Owner != nil) != d.repository || !strings.Contains(item.Keywords, id) || !strings.Contains(item.Keywords, d.Title) || !strings.Contains(item.Keywords, localize("en", d.Title)) {
			t.Fatal("wrong owner or search terms", target)
		}
	}
	if saved := commands["user.saved"]; saved.Title != "Saved" || saved.Disabled == "" {
		t.Fatal("lost archived command hint")
	}
}
