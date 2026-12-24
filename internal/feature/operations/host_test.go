package operations

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/operation"
	"xggit/internal/operationsview"
)

type fakeHost struct {
	featuretest.Host
	engine     Engine
	store      *operation.Store
	repository string
	hidden     bool
	refuses    error
	opened     []string
	guarded    uint64
}

func newHost() *fakeHost { return &fakeHost{store: operation.New()} }

func (h *fakeHost) History() *Engine        { return &h.engine }
func (h *fakeHost) Store() *operation.Store { return h.store }
func (h *fakeHost) Repository() string      { return h.repository }
func (h *fakeHost) Windowed() bool          { return !h.hidden }
func (h *fakeHost) Diagnostics(operation, task string) (*feature.Step, error) {
	if h.refuses != nil {
		return nil, h.refuses
	}
	return feature.NewStep(feature.Host(h), feature.Intent[feature.Host](logs{h, operation + " " + task}))
}

// logs stands for the console, which opens for an operation.
type logs struct {
	h     *fakeHost
	names string
}

func (v logs) Start(feature.Host) (feature.Start, error) {
	return feature.Start{Target: cmdkernel.Target{Path: "console"}}, nil
}
func (v logs) Apply(feature.Host, *cmdexec.Execution) error {
	v.h.opened = append(v.h.opened, v.names)
	return nil
}
func (v logs) TaskGuard(generation uint64) cmdkernel.Guard {
	v.h.guarded = generation
	return cmdkernel.Guard{}
}

func (h *fakeHost) commands() featuretest.Commands[Host] {
	return featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
}

// record adds a finished operation.
func (h *fakeHost) record(kind, target, status string) string {
	id := h.store.Begin(kind, target, "xggit", "/repo", nil)
	if status != "running" {
		h.store.Finish(id, status, nil, true)
	}
	return id
}

func (h *fakeHost) show(v SavedHistory) {
	v.Operations = true
	h.engine.Restore(h, v)
}

// unsaved is a store that cannot write its records.
func unsaved(t *testing.T) *operation.Store {
	t.Helper()
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s := operation.Open(filepath.Join(file, "history"))
	if s.Status() == "" {
		t.Fatal("the store has no failure")
	}
	return s
}

func arguments(v map[string]any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(raw)
}

func (h *fakeHost) listed() []string {
	out := []string{}
	for _, r := range h.engine.Panel(h, h.frame()).Model.Rows() {
		out = append(out, r.ID)
	}
	return out
}

func (h *fakeHost) frame() Frame { return Frame{Text: h.Text} }

var errRefused = errors.New("refused")

func expect[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func expectList[T comparable](t *testing.T, what string, got, want []T) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

type component struct {
	scene   string
	reading operationsview.Reading
	silent  bool
}

func (c *component) Reading() (string, operationsview.Reading, bool) {
	return c.scene, c.reading, !c.silent
}

func number(n uint64) string { return strconv.FormatUint(n, 10) }
