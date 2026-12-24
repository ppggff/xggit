package keyboard

import (
	"maps"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"xggit/internal/pagekind"
)

type fakeWindow struct {
	place              Place
	region, step, last string
	rows, shown        string
	exporting          bool
	own                []UserShortcut
	asked              []string
}

func (w *fakeWindow) Place() Place                       { return w.place }
func (w *fakeWindow) Region() string                     { return w.region }
func (w *fakeWindow) Identity(target, key string) string { return target + key + w.shown }
func (w *fakeWindow) Step() string                       { w.asked = append(w.asked, "step"); return w.step }
func (w *fakeWindow) Rows() string                       { w.asked = append(w.asked, "rows"); return w.rows }
func (w *fakeWindow) Exporting() bool                    { return w.exporting }
func (w *fakeWindow) Own() []UserShortcut                { w.asked = append(w.asked, "own"); return w.own }
func (w *fakeWindow) LastForm() string                   { return w.last }

type chord struct {
	mods ui.Modifiers
	key  ui.Key
}

func meanings(t *testing.T, w Window) map[chord]string {
	t.Helper()
	out := map[chord]string{}
	for _, s := range Shortcuts(w) {
		c := chord{s.Mods, s.Key}
		if out[c] != "" {
			t.Fatal("two meanings for one chord", s)
		}
		out[c] = s.Command + " " + s.Target + s.Direction
	}
	return out
}

func check(t *testing.T, name string, w Window, want map[chord]string) {
	t.Helper()
	got := meanings(t, w)
	for c, meaning := range want {
		if got[c] != meaning {
			t.Errorf("%s: %v means %q, want %q", name, c, got[c], meaning)
		}
	}
	for c, meaning := range got {
		if _, ok := want[c]; !ok {
			t.Errorf("%s: %v means %q", name, c, meaning)
		}
	}
}

func always() map[chord]string {
	return map[chord]string{{ui.Cmd, ui.KeyO}: "repo.open ", {ui.Cmd, ui.KeyK}: "navigation.open ", {ui.Cmd | ui.Shift, ui.KeyK}: "commands.open ", {ui.Cmd, ui.KeyComma}: "settings.open "}
}

func onPage(more map[chord]string) map[chord]string {
	out := always()
	out[chord{ui.Cmd, ui.KeyR}] = "page.refresh "
	for c, meaning := range more {
		out[c] = meaning
	}
	return out
}

func TestShortcutsByPage(t *testing.T) {
	check(t, "no repository", &fakeWindow{}, always())
	covered := &fakeWindow{place: with(func(p *Place) { p.Covered = true }), step: "search.navigate", own: []UserShortcut{{Target: "mine", Chord: "cmd+alt+shift+j"}}}
	check(t, "covered", covered, onPage(nil))
	covered.place = with(func(p *Place) { p.Palette = true })
	check(t, "palette", covered, onPage(nil))
	if covered.asked != nil {
		t.Error("asked behind a panel", covered.asked)
	}

	regions := map[chord]string{{ui.Cmd, ui.Key1}: "ui.focus sidebar", {ui.Cmd, ui.Key2}: "ui.focus history", {ui.Cmd, ui.Key3}: "ui.focus files", {ui.Cmd, ui.Key4}: "ui.focus content", {ui.Cmd, ui.KeyF}: "ui.focus history-search", {ui.Cmd | ui.Shift, ui.KeyF}: "ui.focus file-filter"}
	check(t, "history", &fakeWindow{place: history()}, onPage(regions))
	delete(regions, chord{ui.Cmd, ui.KeyF})
	check(t, "reading", &fakeWindow{place: history(), region: "content", step: "history.find"}, onPage(regions))
	check(t, "blame", &fakeWindow{place: Place{Open: true, Page: "p", Kind: pagekind.Blame}}, onPage(map[chord]string{{ui.Cmd, ui.Key1}: "ui.focus sidebar", {ui.Cmd, ui.Key2}: "ui.focus blame"}))
	check(t, "search", &fakeWindow{place: search(none)}, onPage(map[chord]string{{ui.Cmd, ui.Key1}: "ui.focus sidebar", {ui.Cmd, ui.Key2}: "ui.focus search-results", {ui.Cmd, ui.Key4}: "ui.focus search-context", {ui.Cmd, ui.KeyF}: "ui.focus search-input"}))
	check(t, "searching while reading", &fakeWindow{place: search(func(p *Place) { p.Subset, p.Context = true, false }), region: "content"}, onPage(map[chord]string{{ui.Cmd, ui.Key1}: "ui.focus sidebar", {ui.Cmd, ui.Key2}: "ui.focus search-results"}))
}

// The list of targets names the chords that lead to them.
func TestTargetsNameTheirChords(t *testing.T) {
	named := map[string]string{}
	for _, v := range targets {
		if v.shortcut != "" {
			named[v.id] = v.shortcut
		}
	}
	letters := map[ui.Key]string{ui.Key1: "1", ui.Key2: "2", ui.Key3: "3", ui.Key4: "4", ui.KeyF: "F"}
	led := map[string]string{}
	for _, kind := range []pagekind.Kind{pagekind.History, pagekind.Blame, pagekind.Search} {
		for _, c := range regionChords {
			name := "⌘"
			if c.mods&ui.Shift != 0 {
				name += "⇧"
			}
			led[chordTarget(c.target, kind)] = name + letters[c.key]
		}
	}
	if !maps.Equal(named, led) {
		t.Error(named, led)
	}
}

func TestStepsAndOwnCommands(t *testing.T) {
	f3, back, mine := chord{0, ui.KeyF3}, chord{ui.Shift, ui.KeyF3}, chord{ui.Cmd | ui.Alt | ui.Shift, ui.KeyJ}
	w := &fakeWindow{place: history(), step: "history.find", rows: "r", own: []UserShortcut{{Target: "mine", Chord: "cmd+alt+shift+j"}}}
	got := meanings(t, w)
	if got[f3] != "history.find next" || got[back] != "history.find previous" || got[mine] != "commands.open mine" {
		t.Error(got)
	}
	w.last = "mine"
	if got := meanings(t, w); got[mine] != "commands.open " {
		t.Error("the form would lose what was entered", got[mine])
	}
	for name, change := range map[string]func(*fakeWindow){
		"nothing to step to": func(w *fakeWindow) { w.step = "" },
		"exporting":          func(w *fakeWindow) { w.exporting = true },
		"reading":            func(w *fakeWindow) { w.region = "content" },
	} {
		v := *w
		change(&v)
		if got := meanings(t, &v); got[f3] != "" || got[back] != "" {
			t.Error(name, got)
		}
	}
}

func TestShortcutsBelongToWhatWasShown(t *testing.T) {
	base := fakeWindow{place: history(), step: "history.find", rows: "r", own: []UserShortcut{{Target: "mine", Chord: "cmd+alt+shift+j"}}}
	listed := Shortcuts(&base)
	for name, tc := range map[string]struct {
		change func(*fakeWindow)
		lost   []string
	}{
		"same":     {func(*fakeWindow) {}, nil},
		"replaced": {func(w *fakeWindow) { w.shown = "other" }, []string{"ui.focus"}},
		"covered":  {func(w *fakeWindow) { w.place.Covered = true }, []string{"ui.focus", "history.find", "commands.open"}},
		"palette":  {func(w *fakeWindow) { w.place.Palette = true }, []string{"history.find", "commands.open"}},
		"rows":     {func(w *fakeWindow) { w.rows = "s" }, []string{"history.find"}},
		"export":   {func(w *fakeWindow) { w.exporting = true }, []string{"history.find"}},
		"reading":  {func(w *fakeWindow) { w.region = "content" }, []string{"history.find"}},
		"own":      {func(w *fakeWindow) { w.own = []UserShortcut{{Target: "mine", Chord: "cmd+alt+shift+k"}} }, []string{"commands.open"}},
	} {
		w := base
		tc.change(&w)
		for _, s := range listed {
			lost := slices.Contains(tc.lost, s.Command) && (s.Command != "commands.open" || s.Target != "")
			if s.Current(&w) == lost {
				t.Errorf("%s: %s %s", name, s.Command, s.Target)
			}
		}
	}
}

func TestParseChord(t *testing.T) {
	for text, want := range map[string]struct {
		chord string
		key   ui.Key
		ok    bool
	}{
		"":                      {"", 0, true},
		"cmd+alt+shift+j":       {"cmd+alt+shift+j", ui.KeyJ, true},
		" Shift+CMD+Alt+J ":     {"cmd+alt+shift+j", ui.KeyJ, true},
		"cmd+alt+shift+a":       {"cmd+alt+shift+a", ui.KeyA, true},
		"cmd+alt+shift+z":       {"cmd+alt+shift+z", ui.KeyZ, true},
		"cmd+alt+shift+q":       {},
		"cmd+alt+shift+v":       {},
		"cmd+alt+shift+1":       {},
		"cmd+alt+shift+jj":      {},
		"cmd+alt+shift+":        {},
		"cmd+cmd+shift+j":       {},
		"cmd+alt+j":             {},
		"cmd+alt+shift+ctrl+j":  {},
		"cmd+shift+control + j": {},
	} {
		chord, key, err := ParseChord(text)
		if chord != want.chord || key != want.key || (err == nil) != want.ok {
			t.Errorf("%q: %q %v %v", text, chord, key, err)
		}
	}
	if _, _, err := ParseChord("cmd+alt+shift+q"); err == nil || err.Error() != "此快捷键由系统或编辑器保留" {
		t.Error(err)
	}
	if _, _, err := ParseChord("cmd+alt+shift+1"); err == nil || err.Error() != "快捷键格式为 cmd+alt+shift+字母" {
		t.Error(err)
	}
}
