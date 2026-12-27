package panels

import (
	"reflect"
	"strconv"
	"testing"
	"time"
	"xggit/internal/feature"
)

type host struct {
	Host
	state             State
	change            *HistoryChange
	opening           Opening
	closed            CloseRequest
	draft             DraftRequest
	program, settings bool
}

func (h *host) Run() string                                            { return "run" }
func (h *host) Notices() State                                         { return h.state }
func (h *host) Mark(v HistoryChange) (feature.Intent[Host], error)     { h.change = &v; return nil, nil }
func (h *host) Open(v Opening) (feature.Intent[Host], error)           { h.opening = v; return nil, nil }
func (h *host) Close(v CloseRequest) (feature.Intent[Host], error)     { h.closed = v; return nil, nil }
func (h *host) Checking() (bool, bool)                                 { return h.program, h.settings }
func (h *host) DraftToken(panel string) string                         { return "token-" + panel }
func (h *host) EditDraft(v DraftRequest) (feature.Intent[Host], error) { h.draft = v; return nil, nil }

func TestFeedbackAndFailuresDoNotRewriteOlderSnapshots(t *testing.T) {
	now := time.Unix(95, 0)
	serial := 0
	id := func() string { serial++; return strconv.Itoa(serial) }
	empty := State{}
	first := empty.WithWorkspaceError("no space").Observe("failed", "open", "export", "saved", now, id)
	view := first.Summary("run", now)
	if serial != 5 || first.Revision() != 5 || first.Count() != 5 || first.Active(now).ID != "2" || first.Active(now).Kind != "workspace" || !view.HasCurrentError || !view.HasUnreadError || view.Unread != 5 || view.Count != 5 || view.HistoryToken != "run:5" || view.ActiveID != "2" || empty.Count() != 0 || empty.WorkspaceError() != "" {
		t.Fatal(first, view)
	}
	// A no-op dismiss and clearing one record only affect the matching ID.
	untouched := first.Read("not-in-history")
	justOpen := first.Read("3")
	if !reflect.DeepEqual(untouched, first) || justOpen.At(2).Unread || !justOpen.At(3).Unread || !justOpen.At(0).Unread || !first.At(2).Unread {
		t.Fatal(justOpen)
	}
	if empty.WithFeedback(Record{At: now, Message: "not shown"}).Active(now).Message != "" {
		t.Fatal("missing feedback identity")
	}
	again := first.Observe("failed", "open", "export", "saved", now, id)
	if !reflect.DeepEqual(again, first) || serial != 5 {
		t.Fatal(again)
	}
	hidden := first.Dismiss("2")
	if hidden.Active(now).ID != "1" || !hidden.Summary("run", now).HasCurrentError || first.Active(now).ID != "2" || !first.At(1).Unread || hidden.At(1).Unread || !hidden.At(0).Unread {
		t.Fatal(hidden)
	}
	next := hidden.WithWorkspaceError("").Observe("other", "", "", "saved", now, id)
	if !first.At(0).Unread || first.Active(now).Kind != "workspace" || next.Count() != 6 || next.Active(now).ID != "6" || first.Count() != 5 {
		t.Fatal(next)
	}
	oneChanged := first.Observe("replaced", "open", "export", "saved", now, id)
	if first.failures["application"].record.Message != "failed" || oneChanged.failures["application"].record.Message != "replaced" || oneChanged.failures["open"].record.Message != "open" || first.failures["open"].record.Message != "open" {
		t.Fatal("unrelated sources replaced", first, oneChanged)
	}
	resolved := next.Observe("", "", "", "saved", now, id)
	if resolved.Summary("run", now).HasCurrentError || resolved.Active(now).Kind != "exported" || resolved.Active(now.Add(Duration)).ID != "" || resolved.Active(now.Add(Duration-time.Nanosecond)).ID != "5" {
		t.Fatal(resolved)
	}
	if resolved.WithExport("", now, id).Active(now).ID != "" || resolved.Dismiss("5").Active(now).ID != "" {
		t.Fatal("export still visible")
	}
	feedback := empty.Feedback(Update, "next", now, id)
	copied := feedback.Feedback("copied", "", now, id)
	if feedback.Count() != 1 || feedback.Active(now).Kind != Update || copied.Count() != 1 || copied.Active(now).Kind != "copied" || copied.Revision() != feedback.Revision() || copied.WithExport("", now, id).Active(now).Kind != "copied" {
		t.Fatal(copied)
	}
	for _, kind := range []string{"copied", "exported", Update} {
		if (Record{Kind: kind}).IsError() {
			t.Fatal(kind)
		}
	}
	if _, e := feedback.Unread(); e {
		t.Fatal("ordinary update marked as error")
	}
	saved := first.Save()
	restored := empty.Restore(saved)
	saved[0].ID = "mutated"
	if restored.At(0).ID != "1" || first.At(0).ID != "1" || restored.Active(now).ID != "" || restored.Summary("run", now).HasCurrentError {
		t.Fatal("transient feedback escaped")
	}
	history := make([]Record, Limit+2)
	for i := range history {
		history[i].ID = strconv.Itoa(i)
	}
	full := empty.Restore(history)
	newer, _ := full.WithRecord(Record{ID: "last", Kind: "error"})
	if full.Count() != Limit || full.At(0).ID != "2" || newer.Count() != Limit || newer.At(0).ID != "3" || newer.At(Limit-1).ID != "last" {
		t.Fatal(full, newer)
	}
}

func TestHistoryCommitRechecksTokenAndPreservesLiveFeedback(t *testing.T) {
	h := &host{state: State{}.Restore([]Record{{ID: "a", Unread: true}, {ID: "b"}, {ID: "c", Unread: true}})}
	for _, args := range []HistoryRequest{{Mode: "read"}, {Mode: "other", ProjectionToken: "run:1"}} {
		if _, e := manageHistory(h, args); e == nil || h.change != nil {
			t.Fatal("invalid target", args)
		}
	}
	if _, e := manageHistory(h, HistoryRequest{Mode: "clear-read", ProjectionToken: "run:1"}); e != nil {
		t.Fatal(e)
	}
	before, after, kind, changed := h.change.Effect()
	b, a := feature.PanelFact.In(before), feature.PanelFact.In(after)
	if !changed || kind != "panel.notification.cleared" || b.Key != "run:1" || a.Key != "run:2" || b.Count != 3 || a.Count != 2 || h.change.Check(h.state, "run") != nil || h.change.Check(h.state, "other") == nil {
		t.Fatal(b, a, kind)
	}
	now := time.Unix(100, 0)
	live := h.state.WithFeedback(Record{ID: "later", At: now})
	left := h.change.Apply(live)
	if left.Active(now).ID != "later" || left.Count() != 2 || left.At(1).ID != "c" || h.change.Check(left, "run") == nil || h.state.Count() != 3 {
		t.Fatal(left)
	}
	if cleared := h.state.WithFeedback(Record{ID: "b", At: now}).ClearRead(); cleared.Active(now).ID != "" {
		t.Fatal(cleared)
	}
	h.state = left
	if _, e := manageHistory(h, HistoryRequest{Mode: "clear-read", ProjectionToken: "run:2"}); e != nil {
		t.Fatal(e)
	}
	if _, _, _, ok := h.change.Effect(); ok || !reflect.DeepEqual(h.change.Apply(left), left) {
		t.Fatal("redundant clear")
	}
	if _, e := manageHistory(h, HistoryRequest{Mode: "read", ProjectionToken: "run:2"}); e != nil {
		t.Fatal(e)
	}
	_, after, kind, changed = h.change.Effect()
	if !changed || kind != "panel.notification.read" || feature.PanelFact.In(after).Key != "run:3" {
		t.Fatal(kind)
	}
	h.state = h.change.Apply(left)
	if n, _ := h.state.Unread(); n != 0 || !left.At(0).Unread || !left.At(1).Unread || h.state.Count() != 2 || h.state.Read("").Revision() != 3 {
		t.Fatal(h.state)
	}
	if _, e := manageHistory(h, HistoryRequest{Mode: "read", ProjectionToken: "run:3"}); e != nil {
		t.Fatal(e)
	}
	if _, _, _, ok := h.change.Effect(); ok || !reflect.DeepEqual(h.change.Apply(h.state), h.state) {
		t.Fatal("redundant read")
	}
}
