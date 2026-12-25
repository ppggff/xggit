package settings

import (
	"encoding/json"
	"errors"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/featuretest"
	"xggit/internal/preferences"
)

type fakeHost struct {
	featuretest.Host
	engine Engine
	store  fakeStore
	git    fakeGit
	drawn  *Reading // what the window shows, if it is drawn
}

func (h *fakeHost) Settings() *Engine { return &h.engine }
func (h *fakeHost) Store() Store      { return &h.store }
func (h *fakeHost) Git() Git          { return &h.git }
func (h *fakeHost) Themes() []string  { return []string{"gitweb", "ocean"} }
func (h *fakeHost) Text(key string) string {
	return "<" + key + ">"
}
func (h *fakeHost) Reading(v Reading) Reading {
	if h.drawn != nil && h.drawn.Version == v.Version {
		return *h.drawn
	}
	return v
}

type fakeStore struct {
	values preferences.Values
	other  int // stored along with the settings
	writes int
	fails  bool
}

func (s *fakeStore) Values() preferences.Values { return s.values }
func (s *fakeStore) Key() string                { return cmdkernel.Key([]any{s.values, s.other}) }
func (s *fakeStore) Save(v preferences.Values) (func(), error) {
	if s.fails {
		return nil, errors.New("disk")
	}
	s.writes++
	return func() { s.values = v }, nil
}

type fakeGit struct {
	verifying bool
	forgotten int
}

func (g *fakeGit) Verifying() bool { return g.verifying }
func (g *fakeGit) Forget()         { g.forgotten++ }

func newHost() *fakeHost {
	h := &fakeHost{store: fakeStore{values: preferences.Defaults()}}
	h.store.values.Theme = "gitweb"
	h.store.values = h.store.values.Known(OpenerIDs())
	return h
}

// opened has the window open over the settings in use.
func opened() *fakeHost {
	h := newHost()
	h.engine.State = State{}.Filled(h.store.values, h.Text).WithWindow(true, 1)
	return h
}

func (h *fakeHost) commands() featuretest.Commands[Host] {
	return featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
}

func (h *fakeHost) do(t *testing.T, id string, arguments any) *cmdexec.Execution {
	t.Helper()
	return h.commands().Run(t, id, encoded(t, arguments))
}

func (h *fakeHost) refuses(t *testing.T, id string, arguments any, reason string) {
	t.Helper()
	before := h.snapshot(t)
	h.commands().Refuses(t, id, encoded(t, arguments), reason)
	if after := h.snapshot(t); after != before {
		t.Errorf("%s %v changed something:\n%s\n%s", id, arguments, before, after)
	}
}

func (h *fakeHost) set(t *testing.T, name, value string) *cmdexec.Execution {
	t.Helper()
	return h.do(t, "settings.edit", Edit{Fields: []Field{{Name: name, Value: value}}})
}

func (h *fakeHost) snapshot(t *testing.T) string {
	return encoded(t, []any{h.engine.State.Save(), h.engine.Report(h), h.engine.State.placed().reveals, h.store.values, h.store.writes, h.git})
}

func encoded(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
