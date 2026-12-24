package app

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/about"
	"xggit/internal/updatesui"
	"xggit/internal/updatesview"

	"github.com/egoist/mygo/ui"
)

func TestAboutPanelUsesInstalledNotesAndStableLinkCommands(t *testing.T) {
	for _, locale := range []struct{ code, title, notes, scroller, releases, close string }{
		{"zh-Hans", "关于 xggit", "本版本更新说明", "更新说明", "全部发布记录", "关闭"},
		{"en", "About xggit", "Release notes for this version", "Release notes", "All releases", "Close"},
	} {
		t.Run(locale.code, func(t *testing.T) {
			a, _, _ := operationFixture(t)
			a.prefs.Language = locale.code
			a.about.state = about.New("# First installed change\n\n" + strings.Repeat("- An installed change.\n", 40) + "\nLast installed change")
			var opened []string
			a.openExternal = func(url string) error { opened = append(opened, url); return nil }
			if state := a.UIState(); state.Panels.About || !state.About.HasReleaseNotes || state.About.Token != "" {
				t.Fatal("unexpected startup About state", state.About)
			}
			if menu := a.aboutAppMenu(); menu.Submenu[0].Label != locale.title || menu.Submenu[0].Click == nil {
				t.Fatal("native About menu is missing its localized command entry")
			}
			installSettingsViewFixture(a)
			openTestPanel(t, a, "app.about", cmdexec.Args{})
			if !a.UIState().Panels.Settings {
				t.Fatal("opening About discarded the settings draft")
			}
			oldFrame := a.aboutProjection()
			old := oldFrame.Values()
			tt := ui.NewTester(a.view, 1100, 720)
			tt.SetLocale(locale.code)
			box, found := tt.Find(locale.scroller)
			link, linkFound := tt.Find(locale.releases)
			if !found || box.H == 0 || box.H > 220 || !linkFound || link.Y+link.H > box.Y || !tt.HasText(locale.title) || !tt.HasText(locale.notes) {
				t.Fatal("About title or installed Markdown did not render", tt.Texts())
			}
			visible := func(label string) bool {
				row, found := tt.Find(label)
				return found && row.H > 0 && row.Y+row.H/2 >= box.Y && row.Y+row.H/2 < box.Y+box.H
			}
			if !visible("First installed change") || visible("Last installed change") {
				t.Fatal("About notes did not start at the top")
			}
			tt.Scroll(box.X+box.W/2, box.Y+box.H/2, 0, 3000)
			tt.Frame()
			if visible("First installed change") || !visible("Last installed change") {
				t.Fatal("About notes did not scroll")
			}
			if after, found := tt.Find(locale.releases); !found || after != link {
				t.Fatal("scrolling moved the GitHub controls")
			}
			if !strings.Contains(old.Version, a.UIState().AppVersion) || !strings.Contains(old.BuildLabel, a.UIState().Build) || !tt.HasText(old.BuildLabel) {
				t.Fatal("About projected a different build", old.Version, old.BuildLabel)
			}
			for _, label := range []string{"github.com/ppggff/xggit", locale.releases} {
				if _, ok := tt.AccessByRole(ui.RoleLink, label); !ok {
					t.Fatal("missing accessible text link", label)
				}
				if _, ok := tt.AccessByRole(ui.RoleButton, label); ok {
					t.Fatal("text link was still exposed as a button", label)
				}
				if err := tt.Click(label); err != nil {
					t.Fatal(err)
				}
				if r := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1]); r.CommandID != "about.link" || r.Status != "completed" || len(r.Receipts) != 1 {
					t.Fatal("link bypassed its stable command", r)
				}
			}
			want := []string{buildinfo.RepositoryURL, buildinfo.RepositoryURL + "/releases"}
			if !slices.Equal(opened, want) {
				t.Fatal("unexpected browser destinations", opened)
			}
			if r := openTestPanel(t, a, "panel.close", cmdexec.Args{Panel: "about"}); a.UIState().Panels.About || !a.UIState().Panels.Settings {
				t.Fatal("closing About disturbed the underlying panel", r)
			}
			openTestPanel(t, a, "app.about", cmdexec.Args{})
			if state := a.UIState(); !state.Panels.About || state.About.Token == old.Token || a.updates.State.Open() || a.updates.Task().Busy {
				t.Fatal("reopening About reused an old session or touched the updater", state.About)
			}
			a.consumeAboutActions(oldFrame, []updatesui.Action{{Kind: updatesview.OpenProject, Scene: old.Scene, Token: old.Token, Key: "repository", Source: "link"}})
			if r := a.ExecuteUICommand(commandRequest("about.link", `{"target":"https://example.org"}`)); r.Status == "completed" {
				t.Fatal("link accepted an arbitrary destination", r)
			}
			if !slices.Equal(opened, want) {
				t.Fatal("stale or unapproved link opened a browser", opened)
			}
			tt.Frame()
			if !visible("First installed change") || visible("Last installed change") {
				t.Fatal("reopened About inherited the old scroll position")
			}
			if err := tt.Click(locale.close); err != nil || a.UIState().Panels.About {
				t.Fatal("localized close button did not close About", err)
			}
		})
	}
}

func TestAboutShowsVersionAndLinksWithoutBundledNotes(t *testing.T) {
	a, _, _ := operationFixture(t)
	a.prefs.Language = "en"
	openTestPanel(t, a, "app.about", cmdexec.Args{})
	tt := ui.NewTester(a.aboutView, 900, 600)
	if a.UIState().About.HasReleaseNotes || !tt.HasText("This build has no bundled release notes.") || !tt.HasText("All releases") {
		t.Fatal("missing notes made About unavailable", tt.Texts())
	}
	a.openExternal = func(string) error { return errors.New("desktop handoff failed") }
	if err := tt.Click("All releases"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	result := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	if result.Status != "failed" || len(result.Receipts) != 0 || !tt.HasText("Could not open the browser") {
		t.Fatal("failed browser handoff did not stay visible without a success receipt", result)
	}
	tt.Key(0, ui.KeyEscape)
	if a.UIState().Panels.About {
		t.Fatal("Escape did not close About through its command")
	}
}
