package settings

import (
	"testing"

	"xggit/internal/preferences"
	"xggit/internal/settingsui"
	"xggit/internal/viewstate"
	"xggit/internal/workspacesnapshot"
)

func fontOf(family string, size int) workspacesnapshot.AppTypeface {
	return workspacesnapshot.AppTypeface{Family: family, Size: size}
}

func TestTheWindowComesBackAsItWas(t *testing.T) {
	h := opened()
	h.do(t, "settings.edit", Edit{Fields: []Field{{Name: "font", Value: "Menlo"}, {Name: "fontSize", Value: "1e"}, {Name: "autoHistoryLimit", Value: "later"}}})
	h.do(t, "settings.edit", Edit{Category: "reading"})
	h.engine.Scrolled(3, 40)
	h.engine.Read(h, 1, []settingsui.NumberReading{{Key: "font-size", Reading: viewstate.InputReading{Anchor: 1, Caret: 2, Focused: true}}})
	saved := h.engine.Saved(h)
	b := newHost()
	b.engine.State.session = 5
	b.engine.State.reading.Version = 7
	b.engine.Restore(b, saved, false)
	s := b.engine.State
	if !s.Open() || s.Session() != 5 || s.Category() != "reading" || s.LimitText() != "later" || s.Key(b.Text) != h.engine.State.Key(h.Text) || s.reading != (Reading{X: 3, Y: 40, Version: 8}) {
		t.Errorf("%+v", s)
	}
	if n := s.numbers["font-size"]; n != (viewstate.NumberInput{NumberDraft: viewstate.NumberDraft{Draft: "1e", Initialized: true}, InputReading: viewstate.InputReading{Anchor: 1, Caret: 2, Focused: true, RestoreNext: true}}) {
		t.Error(n)
	}
	saved.Numbers["font-size"].Draft = "changed"
	if s.numbers["font-size"].Draft != "1e" {
		t.Error("the window writes to what was saved")
	}
	if b.store.writes != 0 || b.git.forgotten != 0 {
		t.Error("restoring did something")
	}
}

func TestAWindowOfAnOlderVersionIsCompleted(t *testing.T) {
	h := newHost()
	h.store.values.GraphLaneSpacing, h.store.values.DiffMarkerPosition = 40, preferences.MarkersNative
	for name, c := range map[string]struct {
		saved     SavedSettings
		returns   bool
		completed bool
		numbers   bool
	}{
		"open":     {SavedSettings{Settings: true}, false, true, true},
		"returned": {SavedSettings{}, true, true, false},
		"closed":   {SavedSettings{}, false, false, false},
		"numbers":  {SavedSettings{Numbers: map[string]*viewstate.NumberInput{"font-size": nil}}, false, false, true},
	} {
		h.engine.Restore(h, c.saved, c.returns)
		s := h.engine.State
		if (s.form.GraphLaneSpacing == 40 && s.form.DiffMarkerPosition == preferences.MarkersNative) != c.completed || (s.numbers != nil) != c.numbers || c.numbers && len(s.Numbers(h.Text)) != len(catalog.numbers) {
			t.Errorf("%s %+v", name, s)
		}
	}
	if s := Restore(SavedSettings{SettingsCategory: "later"}); s.Category() != "general" || s.Save().SettingsCategory != "later" || s.Shows("general") {
		t.Error("the category of another version was replaced")
	}
	if s := Restore(SavedSettings{Settings: true, SettingsCategory: "reading"}); !s.Shows("reading") || s.WithWindow(false, 0).Shows("reading") {
		t.Error("the open category")
	}
}

func TestScrollingIsReadFromTheWindow(t *testing.T) {
	h := opened()
	h.engine.State.reading = Reading{Y: 5, Version: 3}
	h.drawn = &Reading{X: 1, Y: 60, Version: 3}
	if v := h.engine.Saved(h); v.SettingsX != 1 || v.SettingsY != 60 {
		t.Error(v)
	}
	h.engine.Restore(h, SavedSettings{SettingsY: 7}, false)
	if v := h.engine.Saved(h); v.SettingsY != 7 || h.engine.State.reading.Version != 4 {
		t.Error("the old window moved the new one", v)
	}
}

func TestReadingACursorChangesNoText(t *testing.T) {
	h := opened()
	before := h.engine.State
	key := before.Key(h.Text)
	read := func(session uint64, field string, v viewstate.InputReading) viewstate.NumberInput {
		h.engine.Read(h, session, []settingsui.NumberReading{{Key: field, Reading: v}})
		return h.engine.State.numbers["font-size"]
	}
	if n := read(1, "font-size", viewstate.InputReading{Anchor: -3, Caret: 99, Focused: true, RestoreNext: true}); n.InputReading != (viewstate.InputReading{Caret: 2, Focused: true}) || n.Draft != "13" {
		t.Error(n)
	}
	if before.numbers["font-size"].Caret != 0 || h.engine.State.Key(h.Text) != key {
		t.Error("an earlier state was written to")
	}
	kept := h.engine.State.numbers["font-size"]
	if read(2, "font-size", viewstate.InputReading{}) != kept {
		t.Error("another window moved the cursor")
	}
	if read(1, "missing", viewstate.InputReading{}); len(h.engine.State.numbers) != len(catalog.numbers) {
		t.Error("a field appeared", h.engine.State.numbers)
	}
	h.Closes = true
	if read(1, "font-size", viewstate.InputReading{}) != kept {
		t.Error("read while closing")
	}
	h.Closes = false
	h.engine.State = h.engine.State.WithWindow(false, 1)
	if read(1, "font-size", viewstate.InputReading{}) != kept {
		t.Error("read from a closed window")
	}
}

func TestStatesDoNotShareWhatTheyHold(t *testing.T) {
	h := opened()
	h.do(t, "settings.edit", Edit{Fields: []Field{{Name: "typeface.diff.size", Value: "20"}, {Name: "filesRowHover", Value: "false"}}})
	old := h.engine.State
	was := encoded(t, old.Save())
	h.do(t, "settings.edit", Edit{Fields: []Field{{Name: "typeface.diff.size", Value: "12"}, {Name: "filesRowHover", Value: "true"}, {Name: "fontSize", Value: "20"}}})
	f := old.Form()
	f.Typefaces["diff"], f.ListHoverDisabled[0] = fontOf("x", 9), "x"
	*f.AutomationEnabled = !*f.AutomationEnabled
	old.Save().Numbers["font-size"].Draft = "x"
	r := h.engine.Report(h)
	r.Typefaces["diff"], r.Fields[0] = fontOf("x", 9), "x"
	if encoded(t, old.Save()) != was || h.engine.State.form.Typefaces["diff"].Size != 12 || Fields()[0] == "x" {
		t.Error("an earlier state was written to", encoded(t, old.Save()))
	}
}

func TestALineSpacingSavedOutsideTheWindow(t *testing.T) {
	h := opened()
	if s := h.engine.State.Rebased(24, 32, h.Text); s.form.GraphLaneSpacing != 32 || s.Numbers(h.Text)["graphLaneSpacing"] != (Number{"32", true}) || h.engine.State.form.GraphLaneSpacing != 24 || h.engine.State.numbers["graph-lane-spacing"].Draft != "24" {
		t.Errorf("%+v", s)
	}
	if s := h.engine.State.Rebased(20, 32, h.Text); s.form.GraphLaneSpacing != 24 {
		t.Error("another spacing was replaced")
	}
	for _, typed := range []string{"", "3", "24.0"} {
		h.set(t, "graphLaneSpacing", typed)
		if s := h.engine.State.Rebased(24, 32, h.Text); s.form.GraphLaneSpacing != 24 || s.Numbers(h.Text)["graphLaneSpacing"].Text != typed {
			t.Errorf("typing was replaced %q", typed)
		}
	}
	bare := Restore(SavedSettings{SettingsDraft: preferences.Form{GraphLaneSpacing: 24}})
	if s := bare.Rebased(24, 32, h.Text); s.form.GraphLaneSpacing != 32 || s.numbers != nil {
		t.Errorf("%+v", s)
	}
}

func TestTheKeyNamesWhatIsTyped(t *testing.T) {
	h := opened()
	seen := map[string]string{h.engine.State.Key(h.Text): "start"}
	for _, f := range []Field{{Name: "font", Value: "x"}, {Name: "autoHistoryLimit", Value: "x"}, {Name: "fontSize", Value: "x"}, {Name: "fontSize", Value: "xy"}, {Name: "typeface.diff.size", Value: "12"}} {
		h.set(t, f.Name, f.Value)
		key := h.engine.State.Key(h.Text)
		if other, ok := seen[key]; ok {
			t.Error(f, "is like", other)
		}
		seen[key] = f.Name + f.Value
	}
	s := h.engine.State
	if s.WithTheme("ocean").Key(h.Text) == s.Key(h.Text) || s.WithTheme("ocean").Form().Theme != "ocean" || s.Form().Theme != "gitweb" {
		t.Error("a theme")
	}
	if s.Lifetime("run") == s.WithWindow(true, 9).Lifetime("run") || s.Lifetime("run") == s.Lifetime("other") {
		t.Error("texts of another window go on")
	}
}

func TestTheEndsOfARangeAreAllowed(t *testing.T) {
	f := catalog.byName["fontSize"].number.current(preferences.Form{}, func(s string) string { return s })
	for typed, want := range map[string]bool{"9": true, "30": true, " 12 ": true, "8.9": false, "30.1": false, "": false, "NaN": false, "Inf": false} {
		if _, ok := f.parse(typed); ok != want {
			t.Error(typed, ok)
		}
	}
	for typed, want := range map[string]bool{"1": true, "1000000000": true, "0": true, "-1": true, "-2": false, "1000000001": false} {
		if _, ok := parseLimit(typed, func(s string) string { return s }); ok != want {
			t.Error(typed, ok)
		}
	}
}

func TestOpeningAgainForgetsWhatWasTyped(t *testing.T) {
	h := opened()
	h.set(t, "fontSize", "x")
	h.set(t, "tabWidth", "7")
	s := h.engine.State.Filled(h.store.values, h.Text)
	if got := s.Numbers(h.Text); got["fontSize"] != (Number{"13", true}) || got["tabWidth"] != (Number{"4", true}) {
		t.Error(got)
	}
}

func TestANumberIsJudgedAnewWhenItReturns(t *testing.T) {
	h := opened()
	h.set(t, "fontSize", "99")
	saved := h.engine.Saved(h)
	n := saved.Numbers["font-size"]
	n.Valid = true
	saved.Numbers["font-size"] = n
	h.engine.Restore(h, saved, false)
	if h.engine.State.Numbers(h.Text)["fontSize"].Valid {
		t.Error("a saved mark is trusted")
	}
	if !h.window(WindowInput{}).Values().SaveDisabled {
		t.Error("the window can save it")
	}
}

func TestAWindowBeforeItIsFilledShowsTheForm(t *testing.T) {
	h := newHost()
	h.engine.State.form = h.store.values.Form()
	if f := field(t, h.window(WindowInput{}), "fontSize"); f.NumberState.Draft != "13" || f.Invalid {
		t.Error(f)
	}
}

func TestSettingsCloseFactKeepsProbeGeneration(t *testing.T) {
	v := State{}
	text := func(s string) string { return s }
	fact := v.WindowFact("drafts", text, 5, true)
	if fact.Panel != "settings" || fact.Mode != "drafts" || fact.Key != v.Key(text) || fact.SettingsSession != v.Session() || fact.ProbeGeneration != 5 || !fact.ProbeRunning {
		t.Fatal(fact)
	}
}

type observedSettingsHost struct {
	*fakeHost
	reads int
}

func (h *observedSettingsHost) Text(label string) string {
	h.reads++
	return h.fakeHost.Text(label)
}

func TestSettingsReportObservesOneDraftPerQuery(t *testing.T) {
	h := &observedSettingsHost{fakeHost: opened()}
	check := func() Report {
		t.Helper()
		// Some historic numeric keys depend on the active language. Comparing
		// with one read avoids pinning a fixed number of translated labels.
		h.reads = 0
		key := h.engine.State.Key(h.Text)
		once := h.reads
		h.reads = 0
		r := h.engine.Report(h)
		if r.Key != key || h.reads != once {
			t.Fatal("report and draft observed different inputs", h.reads, once)
		}
		if r.Token != h.engine.Token(h) {
			t.Fatal("report cannot target its own draft")
		}
		return r
	}
	initial := check()
	h.set(t, "fontSize", "1e")
	edited := check()
	if initial.Key == edited.Key || initial.Token == edited.Token {
		t.Fatal("stale draft after incomplete numeric input")
	}
	h.do(t, "settings.edit", Edit{Reveal: "cliUsageRecording"})
	moved := check()
	if edited.Key != moved.Key || edited.Token == moved.Token || moved.Category != "connection" {
		t.Fatal("field navigation and editing have different invalidation rules")
	}
}
