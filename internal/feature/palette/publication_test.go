package palette

import (
	"testing"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

func TestPollResultRequiresAnotherSecondAndTheOriginalSession(t *testing.T) {
	p := State{}.WithVisibility(true, 7)
	run := func() string { return "a" }
	now := time.Unix(20, 0)
	if _, due := PollResult(p, false, "accepted", "request", now.Add(-time.Second), now, nil); due {
		t.Fatal("polled early")
	}
	v, due := PollResult(p, false, "accepted", "request", now.Add(-time.Second-time.Nanosecond), now, run)
	if !due || v.Current(p, false, "accepted", "request", run) {
		t.Fatal("undelivered poll accepted")
	}
	v.Result = cmdexec.Result{RequestID: "request", Status: "completed"}
	if !v.Current(p, false, "accepted", "request", run) || v.Current(p, false, "completed", "request", run) || v.Current(p, false, "accepted", "request", func() string { return "b" }) || v.Current(p.WithVisibility(true, 8), false, "accepted", "request", run) {
		t.Fatal(v)
	}
	next, doc := p.WithOutput(v.Result)
	if doc == nil || next.Reading() == nil || next.OutputKey() == "" || OutputWindow(next, "a", "editor", doc).OutputToken() == "" {
		t.Fatal(next)
	}
	if repeated, replacement := next.WithOutput(v.Result); replacement != nil || repeated.OutputKey() != next.OutputKey() {
		t.Fatal("replaced identical content")
	}
}
func TestRestoreSavedFieldsDoesNotReplayACommand(t *testing.T) {
	if _, ok := SavedFields(SavedPanel{}, nil, nil, nil); ok {
		t.Fatal("empty form")
	}
	v := SavedPanel{ID: "user.example", Values: map[string]string{"name": "text", "unexpected": "value"}}
	get := func(id string) (feature.CommandSpec, bool) {
		return feature.CommandSpec{Parameters: []feature.Parameter{{Name: "name"}}}, id == v.ID
	}
	if _, ok := SavedFields(SavedPanel{ID: "missing"}, get, nil, nil); ok {
		t.Fatal("removed command restored")
	}
	out, ok := SavedFields(v, get, func(string) bool { return true }, func(string) func(map[string]string) { return nil })
	if !ok || len(out) != 1 || out["name"] != "text" {
		t.Fatal(out)
	}
	token := cmdkernel.StateToken{Run: "run", Revision: 12}
	result := RestoredState(1, token, cmdexec.Context{PageID: "page"}, "snapshot")
	if result.BeforeToken != token || result.AfterToken != token || result.OriginContext.PageID != "page" || result.Status != "completed" || result.Data != "snapshot" || result.RequestID != "" {
		t.Fatal(result)
	}
	v.OutputExpanded = true
	if !RebuildOutput(State{outputLimited: true}, v) || RebuildOutput(State{}, v) {
		t.Fatal("preview expansion")
	}
}
