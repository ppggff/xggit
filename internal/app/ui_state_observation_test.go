package app

import (
	"crypto/sha256"
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"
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
		if got := uiStateFingerprint(v); got != sha256.Sum256(data) {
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
	background.query.Exact = []string{"old"}
	a.sessions.At(0).pages.Append(background)
	previous := a.uiStateToken()
	background.query.Exact[0] = "new"
	if a.uiStateToken() == previous {
		t.Fatal("background in-place change missed")
	}
	previous = a.uiStateToken()
	p.query.Exact[len(p.query.Exact)-1] = "changed tail"
	if a.uiStateToken() == previous {
		t.Fatal("tail change missed by compact fence")
	}
	previous = a.uiStateToken()
	for id := range p.selected.All() {
		p.selected.Remove(id)
		break
	}
	p.selected.Add("replacement")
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
	p.query.Exact = []string{}
	if a.uiStateToken() == first {
		t.Fatal("nil and empty observable values merged")
	}
	p.selected.Add("old")
	a.uiStateToken()
	copy := *p
	copy.selected = historySelected{}
	copy.selected.Add("new") // same revision/count in a different owner
	_, oldKey := p.observation.fingerprints(p)
	_, newKey := copy.observation.fingerprints(&copy)
	if oldKey == newKey {
		t.Fatal("copied page inherited original selection cache")
	}
}

// The compact fence encodes these four fields in registry order. Guard that
// contract if a new field is added to the observed builtin command schema.
func TestBuiltinObservationFenceFields(t *testing.T) {
	a := stateScaleFixture("history", 3)
	for _, language := range []string{"en", "zh-Hans"} {
		a.prefs.Language = language
		state := a.observeUIState(false)
		for _, spec := range state.Commands {
			if spec.Definition.Origin != "builtin" {
				continue
			}
			want := UICommandSpec{ID: spec.ID, Title: spec.Title, Disabled: spec.Disabled, Definition: UICommandDefinitionInfo{Origin: "builtin", Kind: spec.Definition.Kind}}
			if !reflect.DeepEqual(spec, want) {
				t.Fatalf("new builtin field requires observation: %s", spec.ID)
			}
		}
		if state.Token != a.UIState().Token {
			t.Fatal("public state and compact fence disagree")
		}
	}
}
