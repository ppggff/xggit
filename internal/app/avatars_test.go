package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/avatar"
	"xggit/internal/cmdexec"
)

func TestAvatarSettingsKeepDraftAppliedAndRestartedValuesApart(t *testing.T) {
	a, _, _ := operationFixture(t)
	if state := a.UIState().Layout; state.AvatarSource != avatar.Letters || state.AvatarShape != avatarRounded {
		t.Fatal("defaults changed", state.AvatarSource, state.AvatarShape)
	}
	auxiliaryRun(t, a, "settings.open", cmdexec.Args{})
	directory := t.TempDir()
	auxiliaryRun(t, a, "settings.edit", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "avatarSource", Value: avatar.Local}, {Name: "avatarDirectory", Value: directory}, {Name: "avatarShape", Value: avatarCircle}}})
	for _, field := range []string{"avatarSource", "avatarShape"} {
		if r := a.submitSettingsEdit("test", settingsEditRequest{Fields: []cmdexec.FormField{{Name: field, Value: "unknown"}}}); r.Status != "rejected" {
			t.Fatal("accepted an unknown value", field, r)
		}
	}
	if a.UIState().Layout.AvatarSource != avatar.Letters || a.settingsDraft.AvatarSource != avatar.Local {
		t.Fatal("editing the draft changed the applied source")
	}
	if got := decodeAppReadingPrefs(encodeAppReadingPrefs(a.settingsDraft)); got.AvatarSource != avatar.Local || got.AvatarDirectory != directory || got.AvatarShape != avatarCircle {
		t.Fatal("workspace draft lost the avatar fields", got)
	}
	auxiliaryRun(t, a, "settings.edit", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "avatarDirectory", Value: "~/faces"}}})
	if _, err := a.resolveExecutionConfiguration("settings.apply", cmdexec.Args{}); err == nil {
		t.Fatal("applied a relative folder")
	}
	auxiliaryRun(t, a, "settings.edit", cmdexec.Args{Fields: []cmdexec.FormField{{Name: "avatarDirectory", Value: directory}}})
	auxiliaryRun(t, a, "settings.apply", cmdexec.Args{})
	restarted := &App{}
	restarted.load()
	if state := restarted.UIState().Layout; state.AvatarSource != avatar.Local || state.AvatarShape != avatarCircle || restarted.prefs.AvatarDirectory != directory {
		t.Fatal("restart lost the avatar settings", state)
	}
	restarted.prefs.AvatarSource, restarted.prefs.AvatarShape = "later-version", "star"
	if state := restarted.UIState().Layout; state.AvatarSource != avatar.Letters || state.AvatarShape != avatarRounded {
		t.Fatal("unknown saved values were not normalized", state)
	}
}

func TestLocalAvatarsAreReadForVisibleAuthors(t *testing.T) {
	a, p, _, _, _ := referenceFixture(t)
	s := a.current()
	updates := make(chan func(), 64)
	a.uiPost = func(fn func()) { updates <- fn }
	if len(p.graph.Rows) == 0 {
		t.Fatal("fixture has no history")
	}
	commits, err := s.repo.CommitObjects(t.Context(), []string{p.graph.Rows[0].Commit.OID})
	if err != nil || len(commits) != 1 {
		t.Fatal(commits, err)
	}
	email := commits[0].Identity().Email
	a.requestAvatars(p)
	if a.avatars != nil || p.avatars.job.Busy {
		t.Fatal("letters started a read")
	}
	directory := t.TempDir()
	f, err := os.Create(filepath.Join(directory, email+".png"))
	if err != nil {
		t.Fatal(err)
	}
	picture := image.NewRGBA(image.Rect(0, 0, 32, 32))
	picture.Set(1, 1, color.White)
	if err := png.Encode(f, picture); err != nil {
		t.Fatal(err)
	}
	f.Close()
	a.prefs.AvatarSource, a.prefs.AvatarDirectory = avatar.Local, directory
	defer a.stopAvatars()
	deadline := time.After(20 * time.Second)
	for a.avatarLoader().Images(p.avatars.host)[email] == nil {
		a.requestAvatars(p)
		select {
		case fn := <-updates:
			fn()
		case <-time.After(10 * time.Millisecond):
		case <-deadline:
			t.Fatal("picture never arrived", p.avatars)
		}
	}
	p.avatars.job.Busy, p.avatars.job.Cancel = true, func() {}
	a.prefs.AvatarSource = avatar.Letters
	a.requestAvatars(p)
	if p.avatars.job.Busy {
		t.Fatal("a source without pictures kept reading")
	}
	a.prefs.AvatarSource = avatar.Local
	if v := p.avatars; v.emails[commits[0].Author] != email && p.graph.Rows[0].Commit.Identity().Email == "" {
		t.Fatal("summary author has no address", v.emails)
	}
}

func TestAvatarLettersFollowTheThemeAndStayReadable(t *testing.T) {
	check := func(name string, theme *ui.Theme, palette historyLanePalette) (backgrounds [5]ui.Color) {
		for i, color := range avatarColors(theme, palette) {
			backgrounds[i] = color.Background
			if ratio := themeContrast(color.Text, color.Background); ratio < 4.5 {
				t.Errorf("%s color %d has contrast %.2f", name, i, ratio)
			}
		}
		return backgrounds
	}
	drawn := map[string][5]ui.Color{}
	for _, choice := range themeChoices {
		a := &App{prefs: defaults()}
		a.prefs.Theme = choice.id
		a.refreshTheme()
		var palette historyLanePalette
		ui.NewTester(func(c *ui.Context) { c.SetTheme(a.theme); palette = a.historyLaneColors(c) }, 100, 100)
		drawn[choice.id] = check(choice.id, a.theme, palette)
	}
	if drawn["macos-light"] == drawn["macos-dark"] || drawn["ocean"] == drawn["plum"] {
		t.Error("tints did not follow the theme")
	}
	for _, gray := range []uint8{0, 118, 128, 255} {
		color := ui.RGB(gray, gray, gray)
		check("custom", &ui.Theme{Background: color}, historyLanePalette{color, color, color, color, color})
	}
}
