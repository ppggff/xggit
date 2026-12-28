package app

import (
	"crypto/sha256"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/cmdkernel"
)

func TestUIStateFingerprintMatchesBufferedJSON(t *testing.T) {
	a := stateScaleFixture("exact", 2500)
	state := a.UIState()
	state.Drafts.RepositoryPath = "未提交 <&>\u2028"
	for _, v := range []any{
		state, a.observeUIState(false),
		map[string]any{"b": []string{}, "a": []string(nil)},
		[]any{strings.Repeat("long", 64<<10), math.NaN()},
	} {
		data, _ := json.Marshal(v)
		if got := cmdkernel.StateFingerprint(v); got != sha256.Sum256(data) {
			t.Fatalf("state fingerprint changed for %T", v)
		}
	}
}

func TestCommandObservationMatchesFullStateAndDetectsBackgroundTail(t *testing.T) {
	a := stateScaleFixture("exact", 10000)
	p := a.sessions.At(0).pages.At(0)
	before := a.UIState()
	if got := a.uiStateToken(); got != before.Token {
		t.Fatal("full and compact fences diverge")
	}
	if got := a.UIState(); len(got.Commands) != len(before.Commands) || !reflect.DeepEqual(got.Commands, before.Commands) {
		t.Fatal("full command catalog was compacted")
	}
	background := newPage(p.repo, "background", "history")
	{
		nextQuery := background.timeline.Query()
		nextQuery.Exact = []string{"old"}
		background.timeline = background.timeline.WithQuery(nextQuery)
	}
	a.sessions.At(0).pages.Append(background)
	previous := a.uiStateToken()
	{
		nextQuery := background.timeline.Query()
		nextQuery.Exact[0] = "new"
		background.timeline = background.timeline.WithQuery(nextQuery)
	}
	if a.uiStateToken() == previous {
		t.Fatal("background in-place change missed")
	}
	previous = a.uiStateToken()
	{
		nextQuery := p.timeline.Query()
		nextQuery.Exact[len(nextQuery.Exact)-1] = "changed tail"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	if a.uiStateToken() == previous {
		t.Fatal("tail change missed by compact fence")
	}
	previous = a.uiStateToken()
	for id := range p.timeline.Selected().All() {
		p.timeline = p.timeline.Removing(id)
		break
	}
	p.timeline = p.timeline.Adding("replacement")
	if a.uiStateToken() == previous {
		t.Fatal("same-size selection replacement missed")
	}
	state := a.UIState()
	if state.Token != a.uiStateToken() {
		t.Fatal("full query advanced compact token")
	}
	state.Repositories[0].Pages[0].Selected[0] = "external mutation"
	if a.UIState().Token != state.Token {
		t.Fatal("returned selection aliases cache")
	}
	request := commandRequest("activity.panel", `{"visible":true}`)
	request.Expected = &previous
	if result := a.ExecuteUICommand(request); result.Status != "rejected" || result.Error.Code != "stale_state" {
		t.Fatal("stale command admitted", result)
	}
}

func TestObservationQueryPreservesNilAndCopiedOwner(t *testing.T) {
	a := stateScaleFixture("history", 1)
	p := a.sessions.At(0).pages.At(0)
	first := a.uiStateToken()
	{
		nextQuery := p.timeline.Query()
		nextQuery.Exact = []string{}
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	if a.uiStateToken() == first {
		t.Fatal("nil and empty observable values merged")
	}
	p.timeline = p.timeline.Adding("old")
	a.uiStateToken()
	copy := *p
	copy.timeline = copy.timeline.WithoutSelection()
	copy.timeline = copy.timeline.Adding("new") // same revision/count in a different owner
	_, oldKey := p.observation.fingerprints(p)
	_, newKey := copy.observation.fingerprints(&copy)
	if oldKey == newKey {
		t.Fatal("copied page inherited original selection cache")
	}
}

// Compare against the public registry rather than trusting the compact
// projection to contain every builtin or preserve its order.
func TestBuiltinObservationFenceFields(t *testing.T) {
	a := stateScaleFixture("history", 3)
	for _, language := range []string{"en", "zh-Hans"} {
		a.prefs.Language = language
		state := a.observeUIState(false)
		if state.Commands != nil {
			t.Fatal("private observation exposed a partial catalog")
		}
		fields := a.commandObservationSpecs()
		full := a.UIState()
		if len(fields.Builtins) == 0 || len(fields.Builtins) != commandObservationCount() || len(full.Commands) != len(fields.Builtins) || fields.Users == nil || len(fields.Users) != 0 {
			t.Fatal("missing builtin or changed empty user array")
		}
		for i, spec := range full.Commands {
			want := [4]string{spec.ID, spec.Title, spec.Definition.Kind, spec.Disabled}
			if spec.Definition.Origin != "builtin" || fields.Builtins[i] != want {
				t.Fatalf("builtin observation differs for %s at %d", spec.ID, i)
			}
		}
		if state.Token != full.Token {
			t.Fatal("public state and compact fence disagree")
		}
	}
}
