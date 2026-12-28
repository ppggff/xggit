package app

import (
	"encoding/json"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/workspacenav"
)

func TestPageIsolationExplicitTargetRejectsCachedAmbiguousAndWrongSource(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	accepts := func(p *page) bool { return p != nil }
	cached := newPage(p.repo, "cached worktree", "history")
	if s.workPages == nil {
		s.workPages = map[string]*page{}
	}
	s.workPages["cached"] = cached
	if _, _, err := a.commandOwnerPage(cmdexec.Address{Page: cached.ID()}, accepts); err == nil {
		t.Fatal("cached page accepted as live target")
	}
	other := newPage(p.repo, "duplicate", "history")
	other.installPageState(other.WithID(p.ID()))
	s.pages.Append(other)
	if _, _, err := a.commandOwnerPage(cmdexec.Address{Page: p.ID()}, accepts); err == nil {
		t.Fatal("ambiguous logical id accepted")
	}
	s.pages = workspacenav.Restore(s.pages.Snapshot()[:1], 0)
	if _, _, err := a.commandOwnerPage(cmdexec.Address{Page: p.ID(), Repository: "unrelated source"}, accepts); err == nil {
		t.Fatal("wrong source silently ignored")
	}
	if owner, target, err := a.commandOwnerPage(cmdexec.Address{Page: p.ID(), Repository: p.repo.Identity()}, accepts); err != nil || owner != s || target != p {
		t.Fatal("valid explicit target rejected", err)
	}
}

func TestPageIsolationNewContractsRejectMissingPage(t *testing.T) {
	a, p, _, main, _ := referenceFixture(t)
	for _, tc := range []struct {
		id   string
		args cmdexec.Payload
	}{
		{"history.scope", tabExample{Mode: "only", Target: main}},
		{"sidebar.configure", termExample{Query: cmdexec.Text("must not install")}},
		{"editor.configure", displayExample{Scope: "page", Wrap: cmdexec.Bool(true)}},
	} {
		before := a.UIState().Token
		seq := p.primaryJob.Seq
		result := a.ExecuteUICommand(commandRequest(tc.id, string(cmdexec.EncodeArgs(tc.args))))
		if result.Status != "rejected" || before != a.UIState().Token || p.primaryJob.Seq != seq {
			t.Fatal("missing page borrowed foreground", tc.id, result.Status)
		}
	}
}

func TestPageIsolationSequenceConditionalCommandsKeepCapturedPage(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	q := newPage(p.repo, "foreground", "history")
	s.pages.Append(q)
	s.pages.SelectAt(1)
	run := &commandSequenceRun{owner: s, page: p, sources: map[*session]*sequenceSource{s: {owner: s, page: p, epoch: s.commandEpoch}}, pages: map[*page]uint64{p: p.commandInstance, q: q.commandInstance}}
	for _, id := range []string{"editor.configure", "reader.control", "clipboard.copy"} {
		def, ok := findCommand(id)
		if !ok {
			t.Fatal(id)
		}
		values := map[string]json.RawMessage{"scope": json.RawMessage(`"page"`)}
		owner, target, err := a.sequenceLeafOwner(run, def, values)
		if err != nil || owner != s || target != p || string(values["page"]) != `"`+p.ID()+`"` {
			t.Fatalf("%s lost captured target: %v", id, err)
		}
	}
}

func TestPageIsolationCommandFormRetainsTargetUntilExplicitEdit(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	q := newPage(p.repo, "other", "history")
	s.pages.Append(q)
	openTestPanel(t, a, "commands.open", formExample{Target: "sidebar.configure"})
	captured := a.commandPanel.PageTarget()
	s.pages.SelectAt(1)
	if a.panelOwnerContext().current() != p || a.commandPanel.PageTarget() != captured {
		t.Fatal("form borrowed foreground")
	}
	replacement := newPage(p.repo, "replacement", "history")
	replacement.installPageState(replacement.WithID(p.ID()))
	s.pages.Replace(0, replacement)
	a.executePanelRequest(commandRequest("sidebar.configure", string(cmdexec.EncodeArgs(termExample{Page: p.ID(), Query: cmdexec.Text("must reject")}))))
	if a.commandPanel.result.Status != "rejected" || replacement.sidebar.Filter() != "" {
		t.Fatal("stale form targeted recreated page")
	}
	auxiliaryRun(t, a, "commands.form", formExample{Mode: "edit", Fields: []cmdexec.FormField{{Name: "page", Value: q.ID()}}})
	if a.commandPanel.PageTarget() != q.commandInstance || a.panelOwnerContext().current() != q {
		t.Fatal("explicit form target edit did not rebind")
	}
}
