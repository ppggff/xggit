package connections

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

type fakeHost struct {
	featuretest.Host
	engine     Engine
	settings   fakeSettings
	catalog    fakeCatalog
	windowless bool
	bindError  error
	browser    func(string) error
}

func (h *fakeHost) Connections() *Engine        { return &h.engine }
func (h *fakeHost) Settings() Settings          { return &h.settings }
func (h *fakeHost) Catalog() Catalog            { return &h.catalog }
func (h *fakeHost) Windowed() bool              { return !h.windowless }
func (h *fakeHost) Browser() func(string) error { return h.browser }

func (h *fakeHost) Bind(e gitread.Executor) (*gitread.Binding, error) {
	return gitread.NewBinding(e), h.bindError
}

func (h *fakeHost) commands() featuretest.Commands[Host] {
	return featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
}

// fakeSettings are the saved settings and the window that edits them.
type fakeSettings struct {
	git     string
	other   string // any other setting
	form    SettingsForm
	servers map[string]gitread.SSHConfig
	refuses error
	writes  int
}

func (s *fakeSettings) Git() string                           { return s.git }
func (s *fakeSettings) Key() string                           { return "applied:" + s.git + s.other }
func (s *fakeSettings) Form() SettingsForm                    { return s.form }
func (s *fakeSettings) Servers() map[string]gitread.SSHConfig { return s.servers }

func (s *fakeSettings) SaveGit(executable string) (Written, error) {
	if s.refuses != nil {
		return Written{}, s.refuses
	}
	s.writes++
	return Written{Key: "applied:" + executable + s.other, Install: func() { s.git = executable }}, nil
}

func (s *fakeSettings) SaveServers(servers map[string]gitread.SSHConfig) (func(), error) {
	if s.refuses != nil {
		return nil, s.refuses
	}
	s.writes++
	return func() { s.servers = servers }, nil
}

// fakeCatalog is a catalog on disk, and a window in which one draft is typed.
type fakeCatalog struct {
	store       *repocatalog.Store
	unavailable string
	slot        cmdexec.Slot
	open, shown bool
	draft       string
	fromWindow  bool
	refuses     error
	settled     []Settlement
	changes     bool // the window changes when a profile settles
	settling    func()
}

func (c *fakeCatalog) Store() *repocatalog.Store { return c.store }
func (c *fakeCatalog) Unavailable() string       { return c.unavailable }
func (c *fakeCatalog) Slot() *cmdexec.Slot       { return &c.slot }
func (c *fakeCatalog) Token() string             { return "panel:" + c.draft }
func (c *fakeCatalog) Verifying(fromWindow bool) { c.fromWindow = fromWindow }

func (c *fakeCatalog) Editing(kind, target string) Editing {
	return Editing{Open: c.open, Shown: c.open && c.shown, Key: kind + target + c.draft}
}

func (c *fakeCatalog) SyncGit(executable string) (before, after repocatalog.Catalog, err error) {
	before = c.store.Snapshot()
	if c.refuses != nil {
		return before, before, c.refuses
	}
	if before.Executions[repocatalog.LocalDefaultExecution].Git == executable {
		return before, before, nil
	}
	err = c.store.Update(before.Revision, nil, func(c *repocatalog.Catalog) error { return c.SetApplicationGit(executable) })
	return before, c.store.Snapshot(), err
}

func (c *fakeCatalog) Settle(v Settlement) ([]cmdkernel.Effect, func()) {
	c.settled = append(c.settled, v)
	if c.settling != nil {
		c.settling()
	}
	if !c.changes {
		return nil, func() {}
	}
	return []cmdkernel.Effect{{Kind: "catalog.panel.changed"}}, func() { c.draft = "" }
}

func newHost(t *testing.T) *fakeHost {
	t.Helper()
	store, err := repocatalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	h := &fakeHost{catalog: fakeCatalog{store: store}}
	t.Cleanup(func() { h.engine.Stop(); h.catalog.slot.Stop() })
	return h
}

// edit changes the catalog as another command does.
func (h *fakeHost) edit(t *testing.T, change func(*repocatalog.Catalog) error) {
	t.Helper()
	if err := h.catalog.store.Update(h.catalog.store.Revision(), nil, change); err != nil {
		t.Fatal(err)
	}
}

func (h *fakeHost) prepare(id, arguments string) (feature.Intent[Host], error) {
	return h.commands().Prepare(id, arguments)
}

func (h *fakeHost) start(t *testing.T, id string, v feature.Intent[Host]) *cmdexec.Execution {
	t.Helper()
	return h.commands().Start(t, id, v)
}

func (h *fakeHost) run(t *testing.T, id, arguments string) *cmdexec.Execution {
	t.Helper()
	return h.commands().Run(t, id, arguments)
}

func (h *fakeHost) refuses(t *testing.T, id, arguments, reason string) {
	t.Helper()
	h.commands().Refuses(t, id, arguments, reason)
}

// gitProgram is a program that says it is Git, in a version of its own.
func gitProgram(t *testing.T, version string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "git "+version)
	if err := os.WriteFile(file, []byte("#!/bin/sh\necho git version "+version+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return file
}

// useFakeSSH puts an ssh on PATH that runs its command on this computer, except
// for hosts that are down.
func useFakeSSH(t *testing.T) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\ncase \"$*\" in *down*) echo unreachable >&2; exit 255;; esac\nfor last do :; done\nexec /bin/sh -c \"$last\"\n"
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func (h *fakeHost) window(open bool, address connectionform.Address) {
	h.engine.State = h.engine.State.WithWindow(Form{Open: open, Address: address}, h.engine.State.Session()+1)
}

var errDisk = errors.New("disk is full")

func sameServers(a, b map[string]gitread.SSHConfig) bool { return maps.Equal(a, b) }

func decode[T any](t *testing.T, arguments string) (v T) {
	t.Helper()
	if err := json.Unmarshal([]byte(arguments), &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (s *fakeSettings) Pending() (Change, error) {
	return Change{Kind: "settings.applied", Closes: true, Save: s.SaveGit}, nil
}
