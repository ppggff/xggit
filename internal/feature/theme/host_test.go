package theme

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/featuretest"
	"xggit/internal/themeedit"
)

type fakeHost struct {
	featuretest.Host
	engine   Engine
	settings fakeSettings
	files    fakeFiles
	run      string
	reading  *Reading // what the window shows, if it is drawn
	repaints int
}

func (h *fakeHost) Themes() *Engine                       { return &h.engine }
func (h *fakeHost) Settings() Settings                    { return &h.settings }
func (h *fakeHost) Files() Files                          { return &h.files }
func (h *fakeHost) Translate(language, key string) string { return language + ":" + key }
func (h *fakeHost) Repaint()                              { h.repaints++ }
func (h *fakeHost) Run() string                           { return h.run }
func (h *fakeHost) Reading(value Reading) Reading {
	if h.reading != nil && h.reading.Version == value.Version {
		return *h.reading
	}
	return value
}

type fakeSettings struct {
	chosen    string
	own       map[string]themeedit.Definition
	key       string // of the other settings
	form      Form
	verifying bool
	refuses   error
	writes    int
}

func (s *fakeSettings) Applied() string                      { return s.chosen }
func (s *fakeSettings) Own() map[string]themeedit.Definition { return s.own }
func (s *fakeSettings) System() string                       { return "macos-light" }
func (s *fakeSettings) Key() string                          { return cmdkernel.Key([]any{s.key, s.chosen, s.own}) }
func (s *fakeSettings) Verifying() bool                      { return s.verifying }
func (s *fakeSettings) Form() Form                           { return s.form }
func (s *fakeSettings) FormKey(theme string) string          { return "form " + theme }
func (s *fakeSettings) Show(form Form)                       { s.form = form }
func (s *fakeSettings) Save(chosen string, own map[string]themeedit.Definition) (func(), error) {
	if s.refuses != nil {
		return nil, s.refuses
	}
	s.writes++
	return func() { s.chosen, s.own = chosen, own }, nil
}

type fakeFiles struct {
	slot       cmdexec.Slot
	exporting  bool
	windowless bool
	choose     func() (string, error)
}

func (f *fakeFiles) Slot() *cmdexec.Slot { return &f.slot }
func (f *fakeFiles) Exporting() bool     { return f.exporting }
func (f *fakeFiles) Windowed() bool      { return !f.windowless }
func (f *fakeFiles) Choose() func() (string, error) {
	if f.choose == nil {
		return func() (string, error) { return "", errors.New("asked for a file") }
	}
	return f.choose
}

func newHost() *fakeHost {
	return &fakeHost{run: "run", settings: fakeSettings{chosen: "gitweb", form: Form{Theme: "gitweb"}}}
}

func (h *fakeHost) commands() featuretest.Commands[Host] {
	return featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
}

func (h *fakeHost) do(t *testing.T, id, arguments string) *cmdexec.Execution {
	t.Helper()
	return h.commands().Run(t, "theme."+id, arguments)
}

func (h *fakeHost) refuses(t *testing.T, id, arguments, reason string) {
	t.Helper()
	before := h.snapshot()
	h.commands().Refuses(t, "theme."+id, arguments, reason)
	if h.snapshot() != before {
		t.Errorf("theme.%s %s changed something", id, arguments)
	}
}

func (h *fakeHost) snapshot() string {
	return cmdkernel.Key([]any{h.engine.State.editor, h.engine.State.revision, h.settings.chosen, h.settings.own, h.settings.form})
}

// edit opens the editor for a theme of its own, which is not saved yet.
func editing(t *testing.T, base string) *fakeHost {
	t.Helper()
	h := newHost()
	h.do(t, "editor", fmt.Sprintf(`{"target":%q}`, base))
	return h
}

// withOwn has one saved theme, which is not in use.
func withOwn(t *testing.T) (*fakeHost, string) {
	t.Helper()
	h := newHost()
	own := themeedit.Definition{Version: 1, ID: "custom:own", Name: "Own", Base: "ocean", Colors: map[string]string{"ui.Text": "#eeeeee"}}
	h.settings.own = map[string]themeedit.Definition{own.ID: own}
	return h, own.ID
}

func encoded(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func cloned(own map[string]themeedit.Definition) map[string]themeedit.Definition {
	next := maps.Clone(own)
	for id, t := range next {
		next[id] = themeedit.Clone(t)
	}
	return next
}
