package app

import (
	"reflect"
	"strings"
	"testing"
	"xggit/internal/feature/palette"
)

func TestCommandListChoicesMatchPublicCatalogAndKeepDraftsPrivate(t *testing.T) {
	t.Setenv("XGGIT_STATE_DIR", t.TempDir())
	a := commandObservationFixture()
	a.commands.panel.State = a.commands.panel.WithForm("history.search", a.commands.panel.Values())
	a.commands.panel.State = a.commands.panel.WithVisibility(true, a.commands.panel.Session())
	a.commands.library = a.commands.library.WithSelected("settings.edit")
	a.commands.library = a.commands.library.WithVisibility(true, a.commands.library.Session())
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
			a.commands.library = a.commands.library.WithSource(filter.source)
			a.commands.library = a.commands.library.WithQuery(filter.query)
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
			info := palette.ParameterInformation(byID["settings.edit"].Parameters, 0)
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
	items := a.collectNavigatorSources(navigatorSavedOnly).Rows()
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
	// Candidate IDs participate in saved selection and projection tokens.
	// Direct activation alone cannot detect a change of the legacy spelling.
	for alias, id := range map[string]string{
		"open": "repo.open", "settings": "settings.open", "restart": "app.restart", "updates": "app.updates",
		"diagnostics": "diagnostics.open", "operations": "operations.open", "undo": "history.undo", "redo": "history.redo",
		"working": "workspace.open", "history": "history.main", "refresh": "page.refresh", "back": "navigation.back", "forward": "navigation.forward",
	} {
		item, ok := commands[alias]
		if !ok {
			t.Errorf("missing legacy candidate %s for %s", alias, id)
			continue
		}
		if got, _ := navigatorCommand(item); got != id {
			t.Errorf("candidate %s invokes %s, want %s", alias, got, id)
		}
		want := item
		want.Command = alias
		if item.ID == "" || item.ID != candidateID(want) {
			t.Errorf("candidate %s changed identity", alias)
		}
		if _, duplicate := commands[id]; duplicate {
			t.Errorf("duplicate canonical row for %s", id)
		}
	}
	if saved := commands["user.saved"]; saved.Title != "Saved" || saved.Disabled == "" {
		t.Fatal("lost archived command hint")
	}
}
