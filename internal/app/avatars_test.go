package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"xggit/internal/avatar"
	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/feature/avatars"
	"xggit/internal/feature/settings"
	"xggit/internal/gitread"
	"xggit/internal/settingsview"
	"xggit/internal/stdwidgets"
	"xggit/internal/viewui"
	"xggit/internal/workspacecodec"

	"github.com/egoist/mygo/ui"
)

func TestAvatarSettingsKeepDraftAppliedAndRestartedValuesApart(t *testing.T) {
	a, _, _ := operationFixture(t)
	if state := a.UIState().Layout; state.AvatarSource != avatar.Letters || state.AvatarShape != avatar.Rounded {
		t.Fatal("defaults changed", state.AvatarSource, state.AvatarShape)
	}
	auxiliaryRun(t, a, "settings.open", cmdexec.Empty{})
	directory := t.TempDir()
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{{Name: "avatarSource", Value: avatar.Local}, {Name: "avatarDirectory", Value: directory}, {Name: "avatarShape", Value: avatar.Circle}}})
	for _, field := range []string{"avatarSource", "avatarShape"} {
		if r := submitSettings(a, settings.Edit{Fields: []settings.Field{{Name: field, Value: "unknown"}}}); r.Status != "rejected" {
			t.Fatal("accepted an unknown value", field, r)
		}
	}
	if a.UIState().Layout.AvatarSource != avatar.Letters || settingsForm(a).AvatarSource != avatar.Local {
		t.Fatal("editing the draft changed the applied source")
	}
	if got := workspacecodec.DecodeReadingPreferences(workspacecodec.EncodeReadingPreferences(a.settings.State.Form())); got.AvatarSource != avatar.Local || got.AvatarDirectory != directory || got.AvatarShape != avatar.Circle {
		t.Fatal("workspace draft lost the avatar fields", got)
	}
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{{Name: "avatarDirectory", Value: "~/faces"}}})
	apply, _ := findCommand("settings.apply")
	if _, err := apply.formalRoute.prepare(a, UICommandRequest{ID: apply.ID}, commandInput{}); err == nil {
		t.Fatal("applied a relative folder")
	}
	a.refreshTheme()
	ui.NewTester(func(c *ui.Context) {
		c.SetTheme(a.colors.Theme())
		fields := a.settingsFrame(c).model.Fields()
		i := slices.IndexFunc(fields, func(f settingsview.Field) bool { return f.Name == "avatarDirectory" })
		if i < 0 || !fields[i].Invalid || fields[i].Hidden || fields[i].Lifetime == "" || fields[i].Lifetime != a.textLifetime(fields[i].InputKey) {
			t.Error("folder field", fields[i])
		}
	}, 800, 600)
	auxiliaryRun(t, a, "settings.edit", settingExample{Fields: []cmdexec.FormField{{Name: "avatarDirectory", Value: directory}}})
	auxiliaryRun(t, a, "settings.apply", cmdexec.Empty{})
	restarted := &App{}
	restarted.load()
	if state := restarted.UIState().Layout; state.AvatarSource != avatar.Local || state.AvatarShape != avatar.Circle || restarted.prefs.AvatarDirectory != directory {
		t.Fatal("restart lost the avatar settings", state)
	}
	restarted.prefs.AvatarSource, restarted.prefs.AvatarShape = "later-version", "star"
	if state := restarted.UIState().Layout; state.AvatarSource != avatar.Letters || state.AvatarShape != avatar.Rounded {
		t.Fatal("unknown saved values were not normalized", state)
	}
}

func TestLocalAvatarsAreReadForVisibleAuthors(t *testing.T) {
	a, p, _, _, _ := referenceFixture(t)
	s := a.current()
	updates := make(chan func(), 64)
	a.uiPost = func(fn func()) { updates <- fn }
	if p.timeline.Visible() == 0 {
		t.Fatal("fixture has no history")
	}
	commits, err := s.repo.CommitObjects(t.Context(), []string{p.timeline.VisibleID(0)})
	if err != nil || len(commits) != 1 {
		t.Fatal(commits, err)
	}
	email := commits[0].Identity().Email
	a.requestAvatars(p)
	if a.avatars != nil || p.avatarJob.Busy {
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
	recentTagGit(t, a, "remote", "add", "origin", "https://example.test/owner/project.git")
	a.prefs.AvatarSource, a.prefs.AvatarDirectory = avatar.Local, directory
	defer a.stopAvatars()
	deadline := time.After(20 * time.Second)
	for a.avatarLoader().Images(p.avatars.Host()).Get(email) == nil {
		a.requestAvatars(p)
		select {
		case fn := <-updates:
			fn()
		case <-time.After(10 * time.Millisecond):
		case <-deadline:
			t.Fatal("picture never arrived", p.avatars)
		}
	}
	known := p.avatars
	if known.Host() != "example.test" {
		t.Fatal("the host of the repository was not read", known.Host())
	}
	elsewhere := *s.repo
	elsewhere.Path = filepath.Join(t.TempDir(), "other")
	if err := os.Symlink(s.repo.Path, elsewhere.Path); err != nil {
		t.Fatal(err)
	}
	canceled := false
	p.repo, p.avatarJob.Busy, p.avatarJob.Cancel = &elsewhere, true, func() { canceled = true }
	a.requestAvatars(p)
	if !canceled || p.avatars.Location() != elsewhere.Location() || p.avatars.Emails().Len() != 0 || !p.avatarJob.Busy {
		t.Fatal("another repository did not start over", canceled, p.avatars)
	}
	p.repo = s.repo
	for p.avatarJob.Busy {
		(<-updates)()
	}
	if p.avatarJob.Err != "" {
		t.Fatal("the other repository could not be read", p.avatarJob.Err)
	}
	if p.avatars.Host() != "" || p.avatars.Emails().Len() != 0 || p.avatars.Location() != elsewhere.Location() {
		t.Fatal("authors of the last repository were kept", p.avatars)
	}
	unknown := func(yield func(*gitread.Commit) bool) { yield(&gitread.Commit{OID: "1", Author: "Nobody yet"}) }
	p.avatars, _, _, _ = known.Next(time.Now(), unknown, false)
	if _, _, _, again := p.avatars.Next(time.Now(), unknown, false); again {
		t.Fatal("an author was asked for twice")
	}
	p.avatarJob.Busy, p.avatarJob.Cancel = true, func() {}
	a.prefs.AvatarSource = avatar.Letters
	a.requestAvatars(p)
	if p.avatarJob.Busy {
		t.Fatal("a source without pictures kept reading")
	}
	if _, _, _, again := p.avatars.Next(time.Now(), unknown, false); !again {
		t.Fatal("a stopped lookup cannot start again")
	}
	a.prefs.AvatarSource = avatar.Local
	if v := p.avatars; v.Emails().Get(commits[0].Author) != email && p.timeline.Graph().Rows[0].Commit.Identity().Email == "" {
		t.Fatal("summary author has no address", v.Emails())
	}
}

func TestAvatarLettersFollowTheThemeAndStayReadable(t *testing.T) {
	check := func(name string, theme *ui.Theme, palette historyLanePalette) (backgrounds [5]ui.Color) {
		for i, color := range avatars.Colors(theme, palette) {
			backgrounds[i] = color.Background
			if ratio := viewui.Contrast(color.Text, color.Background); ratio < 4.5 {
				t.Errorf("%s color %d has contrast %.2f", name, i, ratio)
			}
		}
		return backgrounds
	}
	drawn := map[string][5]ui.Color{}
	for _, choice := range colors.Builtin {
		a := &App{prefs: defaults()}
		a.prefs.Theme = choice.ID
		a.refreshTheme()
		var palette historyLanePalette
		ui.NewTester(func(c *ui.Context) { c.SetTheme(a.colors.Theme()); palette = a.historyLaneColors(c) }, 100, 100)
		drawn[choice.ID] = check(choice.ID, a.colors.Theme(), palette)
	}
	if drawn["macos-light"] == drawn["macos-dark"] || drawn["ocean"] == drawn["plum"] {
		t.Error("tints did not follow the theme")
	}
	for _, gray := range []uint8{0, 118, 128, 255} {
		color := ui.RGB(gray, gray, gray)
		check("custom", &ui.Theme{Background: color}, historyLanePalette{color, color, color, color, color})
	}
}

// The avatar request made during render needs the just-scrolled native
// row, but a superseded frame must not replace a restored position.
func TestAvatarViewportUsesTheSameLiveRowAsTheSavedReading(t *testing.T) {
	a, s, p := selectionFixture(t, 200, 40)
	check := func() {
		t.Helper()
		if got, want := p.historyViewportPosition(), captureReading(p).History; got != want {
			t.Fatal(got, want)
		}
	}
	check()
	tt := ui.NewTester(func(c *ui.Context) { a.historyView(c, s, p) }, 1100, 720)
	tt.Frame()
	list, ok := tt.Find("历史列表")
	if !ok {
		t.Fatal("history table missing")
	}
	start := p.historyViewportPosition()
	for range 4 {
		tt.Scroll(list.X+list.W/2, list.Y+list.H/2, 0, 120)
		tt.Frame()
		check()
	}
	if got := p.historyViewportPosition(); got.Row <= start.Row {
		t.Fatal("no visible row change", start, got)
	}
	if _, ok := p.historyComponentPose(); !ok {
		t.Fatal("no live report")
	}
	restored := stdwidgets.ListPosition{Row: 55, Offset: 4}
	p.restoreHistoryPosition(restored)
	check()
	if got := p.historyViewportPosition(); got != restored {
		t.Fatal("old frame replaced a restored row", got)
	}
	p.historySource.owner = nil
	check()
}
