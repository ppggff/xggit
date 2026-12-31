package app

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/cmdexec"
)

// Use a line introduced before HEAD. Falling back to either the current page
// or its selected commit would silently succeed with a different object.
func backgroundBlame(t *testing.T) (*App, *page, *page, string, chan func()) {
	t.Helper()
	a, home, _ := definitionFixture(t)
	q := fileSelectionQueue(a)
	wait := func(r cmdexec.Result) cmdexec.Result { return waitReadLifecycle(t, a, q, r) }
	readRun(t, a, wait, "file.blame", tabExample{Path: "deep/nested/你好 file.go", Revision: home.CommitID()})
	b := a.current().current()
	oid := ""
	for line := range b.blame.All() {
		oid = line.OID
		break
	}
	if b == home || oid == "" || oid == home.CommitID() {
		t.Fatal("expected a second page with a different commit")
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: home.ID()})
	return a, home, b, oid, q
}

func TestStepBindingExplicitBackgroundPage(t *testing.T) {
	for _, same := range []bool{false, true} {
		for _, reveal := range []bool{false, true} {
			t.Run(fmt.Sprintf("same=%t/reveal=%t", same, reveal), func(t *testing.T) {
				a, main, b, _, q := backgroundBlame(t)
				// Use a closable foreground tab so an incorrect fallback really
				// would destroy it, rather than failing on protected main history.
				wait := func(r cmdexec.Result) cmdexec.Result { return waitReadLifecycle(t, a, q, r) }
				readRun(t, a, wait, "todo.open", cmdexec.Empty{})
				home := a.current().current()
				if home == main || home == b {
					t.Fatal("need a distinct foreground page")
				}
				if same {
					r := a.ExecuteUICommand(a.pageCommandRequest("blame.select", fmt.Sprintf(`{"page":%q,"line":"1","reveal":false}`, b.ID())))
					if r.Status != "completed" {
						t.Fatal(r.Error)
					}
				}
				id := saveSequence(t, a, fmt.Sprintf(`{"name":"close selected page","steps":[
					{"id":"pick","command":"blame.select","arguments":{"page":%q,"line":"1","reveal":%t}},
					{"command":"page.close","bindings":[{"argument":"page","source":"step","step":"pick","field":"page"}]}]}`, b.ID(), reveal))
				r := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, "{}")))
				v := sequenceView(t, r)
				s := a.current()
				if r.Status != "completed" || v.Completed != 2 || v.Steps[0].Outputs["page"] != b.ID() || s.pages.Contains(b) || !s.pages.Contains(home) || !s.pages.Contains(main) || s.current() != home {
					t.Fatalf("status %s, output %v, home present %t, selected page present %t", r.Status, v.Steps[0].Outputs, s.pages.Contains(home), s.pages.Contains(b))
				}
				if same && !reveal && v.Steps[0].Effect {
					t.Fatal("no-op claimed a mutation")
				}
			})
		}
	}
}

func TestStepBindingCommitCopiesSelectedLine(t *testing.T) {
	a, home, b, oid, q := backgroundBlame(t)
	head := home.CommitID()
	tt := ui.NewTester(a.view, 1260, 920)
	settleKeyboard(tt)
	for _, c := range []struct{ label, extra, binding, want string }{
		{"bound", "", `,"bindings":[{"source":"step","step":"pick","field":"commit","argument":"target"}]`, oid},
		{"ordinary", "", "", head},
		{"same line", "", `,"bindings":[{"source":"step","step":"pick","field":"commit","argument":"target"}]`, oid},
		{"invalid", `,"target":"not-a-commit"`, "", ""},
		{"literal", fmt.Sprintf(`,"target":%q`, oid), "", oid},
	} {
		before := tt.Clipboard()
		id := saveSequence(t, a, fmt.Sprintf(`{"name":%q,"steps":[
			{"id":"pick","command":"blame.select","arguments":{"page":%q,"line":"1","reveal":false}},
			{"command":"clipboard.copy","arguments":{"kind":"hash","page":%q%s}%s}]}`, c.label, b.ID(), home.ID(), c.extra, c.binding))
		r := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, "{}")))
		v := sequenceView(t, r)
		settleKeyboard(tt)
		if selected, ok := b.blame.Selected(); !ok || selected.OID != oid || a.current().current() != home || home.CommitID() != head {
			t.Fatal("unexpected selection or page")
		}
		if c.want == "" {
			if r.Status == "completed" || tt.Clipboard() != before {
				t.Fatal("invalid target changed clipboard")
			}
			continue
		}
		if r.Status != "completed" || tt.Clipboard() != c.want || v.Steps[0].Outputs["commit"] != oid {
			t.Errorf("%s: %s, output %v, copied HEAD %t, copied origin %t", c.label, r.Status, v.Steps[0].Outputs, tt.Clipboard() == head, tt.Clipboard() == oid)
		}
	}
}

func TestStepConditionalCommitNeverClearsFilter(t *testing.T) {
	for _, kind := range []string{"lightweight", "blob", "annotated"} {
		t.Run(kind, func(t *testing.T) {
			a, p, _ := definitionFixture(t)
			name, oid := typedTagFixture(t, a, kind)
			q := fileSelectionQueue(a)
			wait := func(r cmdexec.Result) cmdexec.Result { return waitReadLifecycle(t, a, q, r) }
			id := saveSequence(t, a, fmt.Sprintf(`{"name":"filter by commit","steps":[{"id":"open","command":"tag.open","arguments":{"target":%q}},{"command":"files.filter","arguments":{"page":%q},"bindings":[{"argument":"query","source":"step","step":"open","field":"commit"}]}]}`, name, p.ID()))
			for i := 0; i < 2; i++ {
				if i > 0 {
					readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
				}
				readRun(t, a, wait, "files.filter", filesExample{Page: p.ID(), Query: cmdexec.Text("keep")})
				r := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, "{}")))
				v := sequenceView(t, r)
				got, has := v.Steps[0].Outputs["commit"]
				filter := p.files.Options().Filter()
				if has {
					if kind != "lightweight" || got != oid || r.Status != "completed" || filter != oid {
						t.Errorf("round %d: wrong commit %q, filter %q, %s", i, got, filter, r.Status)
					}
				} else if v.Completed != 1 || !v.HasEffects || v.Steps[1].RequestID != "" || v.Steps[1].Status != "rejected" || filter != "keep" || r.Status == "completed" || kind == "lightweight" && i == 0 {
					t.Errorf("round %d: %s completed %d, filter %q, missing output", i, r.Status, v.Completed, filter)
				}
			}
		})
	}
}

// The active page in a workspace snapshot is not always a destination. A
// background close must not authorize another close of the visible tab.
func TestStepConditionalDestinationStopsBeforeSecondClose(t *testing.T) {
	a, main, b, _, q := backgroundBlame(t)
	wait := func(r cmdexec.Result) cmdexec.Result { return waitReadLifecycle(t, a, q, r) }
	readRun(t, a, wait, "todo.open", cmdexec.Empty{})
	s := a.current()
	visible := s.current()
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"close result","steps":[{"id":"back","command":"page.close","arguments":{"page":%q}},{"id":"again","command":"page.close","bindings":[{"argument":"page","source":"step","step":"back","field":"page"}]}]}`, b.ID()))
	r := drainSequence(t, a, q, a.ExecuteUICommand(a.pageCommandRequest(id, "{}")))
	v := sequenceView(t, r)
	if r.Status == "completed" || v.Completed != 1 || len(v.Steps) != 2 || !v.Steps[0].Effect || v.Steps[0].Outputs["page"] != "" || v.Steps[1].RequestID != "" || v.Steps[1].Status != "rejected" || s.current() != visible || visible == main || s.pages.Contains(b) || !s.pages.Contains(main) {
		t.Fatalf("unexpected close: state=%s, completed=%d, pages=%d, steps=%v", r.Status, v.Completed, s.pages.Len(), v.Steps)
	}
}
