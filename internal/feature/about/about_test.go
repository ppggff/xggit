package about

import (
	"encoding/json"
	"errors"
	"testing"

	"xggit/internal/buildinfo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

type fakeHost struct {
	state   State
	closing bool
	browser func(string) error
	opened  []string
}

func (h *fakeHost) Closing() bool                    { return h.closing }
func (h *fakeHost) Run() string                      { return "run" }
func (h *fakeHost) Text(key string) string           { return key }
func (h *fakeHost) StateToken() cmdkernel.StateToken { return cmdkernel.StateToken{} }
func (h *fakeHost) About() State                     { return h.state }
func (h *fakeHost) Browser() func(string) error      { return h.browser }

func newHost() *fakeHost {
	h := &fakeHost{state: New("notes").WithOpen(true, 3)}
	h.browser = func(url string) error { h.opened = append(h.opened, url); return nil }
	return h
}

func run(t *testing.T, h *fakeHost, intent feature.Intent[Host]) (*cmdkernel.Execution, error) {
	t.Helper()
	start, err := intent.Start(h)
	if err != nil {
		t.Fatal(err)
	}
	k, err := cmdkernel.New(t.Context(), cmdkernel.Start{ExecutionID: "1", CommandID: "about.link", Target: start.Target})
	if err != nil {
		t.Fatal(err)
	}
	return k, intent.Apply(h, &cmdexec.Execution{Kernel: k})
}

func TestLinkOpensOnlyTheProjectPages(t *testing.T) {
	command := Feature().Commands[0]
	for target, url := range map[string]string{"repository": buildinfo.RepositoryURL, "releases": buildinfo.RepositoryURL + "/releases"} {
		h := newHost()
		intent, err := command.Prepare(h, json.RawMessage(`{"target":"`+target+`","projectionToken":"about:run:3"}`))
		if err != nil {
			t.Fatal(err)
		}
		k, err := run(t, h, intent.Intent)
		if err != nil || len(h.opened) != 1 || h.opened[0] != url {
			t.Fatal(target, err, h.opened)
		}
		if r := k.Result.Receipts; len(r) != 1 || r[0].Effects[0].Kind != "about.link.opened" || feature.PanelFact.In(r[0].Effects[0].After).Selected != target {
			t.Fatal("receipt does not name the opened page", r)
		}
	}
	for _, raw := range []string{`{"target":"https://example.org"}`, `{"target":"releases","projectionToken":"about:run:2"}`, `{"target":"releases","extra":1}`} {
		h := newHost()
		if _, err := command.Prepare(h, json.RawMessage(raw)); err == nil {
			t.Fatal("accepted", raw)
		}
	}
}

func TestLinkBelongsToTheWindowItWasPreparedIn(t *testing.T) {
	for name, change := range map[string]func(*fakeHost){
		"closed":   func(h *fakeHost) { h.state = h.state.WithOpen(false, 4) },
		"reopened": func(h *fakeHost) { h.state = h.state.WithOpen(true, 5) },
		"quitting": func(h *fakeHost) { h.closing = true },
		"no app":   func(h *fakeHost) { h.browser = nil },
		"refused":  func(h *fakeHost) { h.browser = func(string) error { return errors.New("no") } },
	} {
		h := newHost()
		intent, err := prepareLink(h, LinkRequest{Target: "releases"})
		if err != nil {
			t.Fatal(err)
		}
		change(h)
		if k, err := run(t, h, intent); err == nil || len(k.Result.Receipts) != 0 || len(h.opened) != 0 {
			t.Fatal(name, err, k.Result.Receipts, h.opened)
		}
	}
	h := newHost()
	h.state = h.state.WithOpen(false, 4)
	if _, err := prepareLink(h, LinkRequest{Target: "releases"}); err == nil || linkUnavailable(h, feature.Question{}) == "" {
		t.Fatal("a closed window still offers its links")
	}
}

func TestStateChangesLeaveTheOldValue(t *testing.T) {
	closed := New(" \n")
	open := closed.WithOpen(true, 1).WithFailure("failed")
	if closed.Open() || closed.Token("run") != "" || closed.HasNotes() {
		t.Fatal("the first value changed", closed)
	}
	if open.Failure() != "failed" || open.WithOpen(true, 2).Failure() != "" || open.Token("run") != "about:run:1" {
		t.Fatal(open)
	}
}
