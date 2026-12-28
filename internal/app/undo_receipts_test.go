package app

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
	"xggit/internal/feature/undo"
	"xggit/internal/feature/workspace"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/workspacenav"
)

func ensureUndoStorage(t *testing.T, a *App) {
	t.Helper()
	if a.resume != nil {
		return
	}
	a.loadWorkspace()
	if a.resume == nil || a.resume.blocked || a.resume.store == nil {
		t.Fatal("isolated undo store unavailable", a.error)
	}
	a.beginWorkspaceFrame()
	store := a.resume.store
	t.Cleanup(func() { store.Close() })
}

func TestForwardInversePayloadMissingPublicationContractFailsClosed(t *testing.T) {
	for _, id := range []string{"favorite.set", "page.close", "history.filter.add"} {
		t.Run(id, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			ensureUndoStorage(t, a)
			s := a.current()
			args := refExample{Kind: "commit", Target: p.CommitID(), Enabled: cmdexec.Bool(true)}
			if id == "page.close" {
				p = newPage(p.repo, "retain this page", "history")
				s.pages.Append(p)
				s.pages.SelectAt(s.pages.Len() - 1)
				args = refExample{Page: p.ID()}
			} else if id == "history.filter.add" {
				args = refExample{Path: "other.txt"}
			}
			before, oldQuery, pages := undo.SaveEntries(s.undo.Entries(false)), p.timeline.Query().Clone(), s.pages.Len()
			stars, applied := cmdkernel.Key(a.prefs.Stars), p.timeline.FilterKey()
			i := builtinCommandRegistry.byID[id]
			d := builtinCommandRegistry.definitions[i]
			defer func() { builtinCommandRegistry.definitions[i] = d }()
			builtinCommandRegistry.definitions[i].formalRoute.prepare = func(a *App, req UICommandRequest, args commandInput) (*preparedCommand, error) {
				prepared, err := d.formalRoute.prepare(a, req, args)
				if err != nil {
					return nil, err
				}
				apply := prepared.run
				prepared.run = func(a *App, e *cmdexec.Execution) error {
					cmdexec.Detach[undoProjection](e)
					return apply(a, e)
				}
				return prepared, nil
			}
			r := wait(a.ExecuteUICommand(a.pageExportRequest(id, args)))
			if r.Status != "failed" || r.Error == nil || len(presentationFacts(r, "favorite.applied")) != 0 || len(presentationFacts(r, "page.closed")) != 0 || len(presentationFacts(r, "page.body.ready")) != 0 || !reflect.DeepEqual(before, undo.SaveEntries(s.undo.Entries(false))) || s.pages.Len() != pages || !reflect.DeepEqual(oldQuery, p.timeline.Query()) || p.timeline.FilterKey() != applied || cmdkernel.Key(a.prefs.Stars) != stars || a.resume.store.HasPairedSnapshot() {
				t.Fatal("missing receipt contract published business state or inverse", r.Status, r.Error)
			}
		})
	}
}

func makeLinkedUndo(t *testing.T, kind string) (*App, *session, *page, func(cmdexec.Result) cmdexec.Result, cmdexec.Result) {
	t.Helper()
	a, p, wait := readingFixture(t)
	ensureUndoStorage(t, a)
	s := a.current()
	var r cmdexec.Result
	switch kind {
	case "favorite":
		r = readRun(t, a, wait, "favorite.set", referenceMenuInput{Kind: "commit", Target: p.CommitID(), Name: "Fixture", Enabled: cmdexec.Bool(true)})
	case "filter":
		r = readRun(t, a, wait, "history.filter.add", historyMenuInput{Path: "other.txt"})
	case "scope":
		refs, err := p.repo.Refs(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		s.refs = refs
		r = readRun(t, a, wait, "history.scope", historyMenuInput{Mode: "only", Target: "refs/heads/" + p.repo.Branch})
	case "close-page":
		readRun(t, a, wait, "file.blame", tabExample{Revision: p.CommitID(), Path: "README.md"})
		r = readRun(t, a, wait, "page.close", cmdexec.Empty{})
	default:
		t.Fatal(kind)
	}
	if s.undo.Len(false) != 1 {
		t.Fatal("expected one inverse payload", kind, s.undo.Len(false))
	}
	c := s.undo.At(false, 0)
	if c.Origin == nil || c.Kind != kind || c.ID == "" {
		t.Fatal("inverse not linked", kind, c.Origin)
	}
	return a, s, p, wait, r
}
func assertUndoLink(t *testing.T, ref *UndoReceiptReference, r cmdexec.Result, kind string, c undoCommand) {
	t.Helper()
	if ref == nil || ref.ExecutionID != r.RequestID || ref.CommandID != r.CommandID || ref.OperationID != r.ActionID || ref.Effect != kind || ref.PayloadKey != undo.Key(c) {
		t.Fatal("bad receipt association", ref, r.CommandID)
	}
	found := false
	for _, receipt := range r.Receipts {
		if receipt.Sequence == ref.Sequence && receipt.CommittedToken == ref.Token {
			for _, effect := range receipt.Effects {
				found = found || effect.Kind == kind
			}
		}
	}
	if !found {
		t.Fatal("link is not an actual committed effect", ref, r.Receipts)
	}
}

func TestUndoReceiptAllOriginalPayloadsBindOnlyCommittedEffects(t *testing.T) {
	for _, kind := range []string{"favorite", "filter", "scope", "close-page"} {
		t.Run(kind, func(t *testing.T) {
			a, s, _, _, r := makeLinkedUndo(t, kind)
			c := s.undo.At(false, 0)
			assertUndoLink(t, c.Origin, r, inverseRegistry.Origin(kind), c)
			view := a.UIState().Repositories[0].Undo
			if view.NextUndo == nil || !view.NextUndo.Linked || view.NextUndo.ID != c.ID {
				t.Fatal("top query missing association")
			}
			view.NextUndo.Origin.ExecutionID = "external"
			if s.undo.At(false, 0).Origin.ExecutionID != r.RequestID {
				t.Fatal("query aliases private association")
			}
			var raw []savedUndo
			data, _ := json.Marshal(undo.SaveEntries(s.undo.Entries(false)))
			json.Unmarshal(data, &raw)
			restored := loadUndo(raw)
			if len(restored) != 1 || !reflect.DeepEqual(s.undo.Entries(false), restored) {
				t.Fatal("association did not round-trip")
			}
			count := s.undo.Len(false)
			e := a.commands.Execution(r.RequestID)
			for _, receipt := range r.Receipts {
				a.consumeUndoReceipt(e, receipt)
			}
			if undoProjectionOf(e) != nil || s.undo.Len(false) != count {
				t.Fatal("terminal re-observation pushed a duplicate inverse")
			}
		})
	}
}

func TestUndoReceiptReplayAndRestartKeepOriginAndLatest(t *testing.T) {
	for _, kind := range []string{"favorite", "filter", "scope", "close-page"} {
		t.Run(kind, func(t *testing.T) {
			a, s, _, wait, _ := makeLinkedUndo(t, kind)
			original := s.undo.At(false, 0)
			r := readRun(t, a, wait, "history.undo", cmdexec.Empty{})
			if s.undo.Len(false) != 0 || s.undo.Len(true) != 1 {
				t.Fatal("undo position not moved")
			}
			c := s.undo.At(true, 0)
			if c.ID != original.ID || !reflect.DeepEqual(c.Origin, original.Origin) {
				t.Fatal("undo replaced original provenance")
			}
			assertUndoLink(t, c.Latest, r, "undo.applied", c)
			var fact *undo.Transition
			for _, receipt := range r.Receipts {
				for _, effect := range receipt.Effects {
					if effect.Kind == "undo.applied" {
						fact = undo.UndoFact.In(effect.After)
						if undo.UndoFact.In(effect.Before).Position != "past" {
							t.Fatal("wrong actual source stack")
						}
					}
				}
			}
			if fact == nil || fact.Position != "future" || fact.EntryID != c.ID || fact.Past != 0 || fact.Future != 1 {
				t.Fatal("missing actual stack transition", fact)
			}
			// Simulate a new process using only saved inverse payloads/links. No stored
			// operation file is loaded or replayed to reconstruct the stacks.
			var saved []savedUndo
			data, _ := json.Marshal(undo.SaveEntries(s.undo.Entries(true)))
			json.Unmarshal(data, &saved)
			s.undo = undo.FromStacks[undoCommand](s.undo.Entries(false), loadUndo(saved))
			b := &App{prefs: a.prefs, sessions: workspacenav.Of(s), resume: a.resume}
			q := fileSelectionQueue(b)
			count := b.commands.Len()
			b.UIState()
			if b.commands.Len() != count || !reflect.DeepEqual(c.Origin, s.undo.At(true, 0).Origin) {
				t.Fatal("restore/query replayed a command")
			}
			redo := b.ExecuteUICommand(b.pageCommandRequest("history.redo", `{}`))
			redo = waitReadLifecycle(t, b, q, redo)
			if redo.Status != "completed" || s.undo.Len(true) != 0 || s.undo.Len(false) != 1 {
				t.Fatal("redo after recovery failed", redo.Status, redo.Error)
			}
			latest := s.undo.At(false, 0)
			assertUndoLink(t, latest.Latest, redo, "redo.applied", latest)
			if !reflect.DeepEqual(latest.Origin, original.Origin) || latest.ID != original.ID || latest.Latest.Token.Run == latest.Origin.Token.Run {
				t.Fatal("recovery rewrote origin or did not use new run")
			}
			t.Cleanup(func() { s.stop() })
		})
	}
}

func TestUndoReceiptRecordingClearAndLegacyRemainIndependent(t *testing.T) {
	t.Run("initial-disabled", func(t *testing.T) {
		a, p, wait := readingFixture(t)
		a.actions.Clear()
		a.actions.SetEnabled(false)
		a.prefs.OperationsDisabled = true
		r := readRun(t, a, wait, "favorite.set", referenceMenuInput{Kind: "commit", Target: p.CommitID(), Enabled: cmdexec.Bool(true)})
		c := a.current().undo.At(false, 0)
		if c.Origin == nil || c.Origin.OperationID != "" || len(a.actions.Snapshot()) != 0 {
			t.Fatal("disabled recorder blocked original inverse association")
		}
		assertUndoLink(t, c.Origin, r, "favorite.applied", c)
	})
	a, s, p, wait, _ := makeLinkedUndo(t, "favorite")
	original := s.undo.At(false, 0)
	a.actions.Clear()
	a.actions.SetEnabled(false)
	a.prefs.OperationsDisabled = true
	r := readRun(t, a, wait, "history.undo", cmdexec.Empty{})
	c := s.undo.At(true, 0)
	if len(a.actions.Snapshot()) != 0 || !reflect.DeepEqual(c.Origin, original.Origin) || c.Latest.OperationID != "" {
		t.Fatal("operation retention controlled undo")
	}
	assertUndoLink(t, c.Latest, r, "undo.applied", c)
	if r := a.ExecuteUICommand(a.pageCommandRequest("operations.receipts", string(cmdexec.EncodeArgs(actionExample{Target: original.Origin.OperationID})))); r.Status != "rejected" {
		t.Fatal("cleared record unexpectedly restored")
	}
	// Legacy payloads remain unknown; an explicit Undo can add a new Latest but
	// cannot retroactively claim that the original action produced a receipt.
	b := bookmark.Bookmark{Kind: "commit", Target: p.repo.Head, Label: "Legacy"}
	a.prefs.Stars[s.repo.Identity()] = []bookmark.Bookmark{b}
	if err := a.persistPrefs(a.prefs); err != nil {
		t.Fatal(err)
	}
	s.undo = undo.FromStacks[undoCommand](loadUndo([]savedUndo{{Kind: "favorite", Bookmark: b, WasStarred: false}}), nil)
	before := a.UIState().Repositories[0].Undo.NextUndo
	if before.Linked || before.ID != "" || before.Origin != nil || before.Latest != nil {
		t.Fatal("legacy load invented provenance")
	}
	r = readRun(t, a, wait, "history.undo", cmdexec.Empty{})
	legacy := s.undo.At(true, 0)
	if legacy.Origin != nil || legacy.Latest == nil || legacy.ID == "" || a.UIState().Repositories[0].Undo.NextRedo.Linked {
		t.Fatal("legacy original origin was fabricated")
	}
	assertUndoLink(t, legacy.Latest, r, "undo.applied", legacy)
}

func TestUndoReceiptNoChangePersistenceFailureAndAsyncCancel(t *testing.T) {
	t.Run("no-change", func(t *testing.T) {
		a, s, p, wait, _ := makeLinkedUndo(t, "favorite")
		c := s.undo.At(false, 0)
		r := readRun(t, a, wait, "favorite.set", referenceMenuInput{Kind: "commit", Target: p.CommitID(), Enabled: cmdexec.Bool(true)})
		if len(r.Receipts) != 0 || s.undo.Len(false) != 1 || !reflect.DeepEqual(c, s.undo.At(false, 0)) {
			t.Fatal("no-change favorite invented undo")
		}
	})
	t.Run("save-failed", func(t *testing.T) {
		a, s, _, wait, _ := makeLinkedUndo(t, "favorite")
		c := s.undo.At(false, 0)
		stars := append([]bookmark.Bookmark(nil), a.prefs.Stars[s.repo.Identity()]...)
		if err := os.Mkdir(prefPath()+".tmp", 0700); err != nil {
			t.Fatal(err)
		}
		r := wait(a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)))
		if r.Status != "failed" || len(r.Receipts) != 0 || !reflect.DeepEqual(stars, a.prefs.Stars[s.repo.Identity()]) || s.undo.Len(true) != 0 || !reflect.DeepEqual(c, s.undo.At(false, 0)) {
			t.Fatal("failed settings write moved favorite/stack", r.Status)
		}
	})
	t.Run("canceled", func(t *testing.T) {
		a, s, p, _, _ := makeLinkedUndo(t, "filter")
		original := s.undo.At(false, 0)
		q := fileSelectionQueue(a)
		r := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
		if r.Status != "accepted" || s.undo.Len(true) != 0 {
			t.Fatal("undo completed before primary body")
		}
		var late func()
		select {
		case late = <-q:
		case <-time.After(10 * time.Second):
			t.Fatal("no queued undo history")
		}
		auxiliaryRun(t, a, "search.input", historyMenuInput{Query: cmdexec.Text("unsubmitted newer draft")})
		late()
		got, _ := a.UICommandResult(r.RequestID)
		if got.Status != "canceled" || s.undo.Len(true) != 0 || s.undo.Len(false) != 1 || !reflect.DeepEqual(original, s.undo.At(false, 0)) || p.timeline.Draft().Text() != "unsubmitted newer draft" {
			t.Fatal("late/canceled undo published", got.Status)
		}
	})
	t.Run("read-failed", func(t *testing.T) {
		a, s, p, wait, _ := makeLinkedUndo(t, "filter")
		original := s.undo.At(false, 0)
		path := p.repo.Path
		if err := os.Rename(path, path+"-away"); err != nil {
			t.Fatal(err)
		}
		defer os.Rename(path+"-away", path)
		r := wait(a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`)))
		if r.Status != "failed" || s.undo.Len(true) != 0 || s.undo.Len(false) != 1 || !reflect.DeepEqual(original, s.undo.At(false, 0)) {
			t.Fatal("failed history moved undo", r.Status)
		}
		for _, receipt := range r.Receipts {
			for _, effect := range receipt.Effects {
				if effect.Kind == "undo.applied" {
					t.Fatal("failed read claimed undo")
				}
			}
		}
	})
}

func TestUndoReceiptMetadataBudgetCannotEvictInverseOnRoundTrip(t *testing.T) {
	a, s, p := operationFixture(t)
	ensureUndoStorage(t, a)
	a.uiPost = func(fn func()) { fn() }
	b := bookmark.Bookmark{Kind: "commit", Target: p.repo.Head, Label: ""}
	if b.Target == "" {
		b.Target = strings.Repeat("a", 40)
	}
	c := undoCommand{Stored: savedUndo{Kind: "favorite", Bookmark: b, WasStarred: false}}
	base, _ := json.Marshal(c.InversePayload())
	c.Bookmark.Label = strings.Repeat("x", undo.PayloadLimit-len(base)-120)
	if !s.pushUndo(c) {
		t.Fatal("near-limit inverse not admitted")
	}
	a.prefs.Stars[s.repo.Identity()] = []bookmark.Bookmark{c.Bookmark}
	r := a.ExecuteUICommand(a.pageCommandRequest("history.undo", `{}`))
	if r.Status != "completed" || s.undo.Len(true) != 1 {
		t.Fatal("near-limit undo failed", r.Status, r.Error)
	}
	data, _ := json.Marshal(undo.SaveEntries(s.undo.Entries(true)))
	if len(data) <= undo.PayloadLimit {
		t.Fatal("fixture did not cross old combined limit")
	}
	var saved []savedUndo
	json.Unmarshal(data, &saved)
	got := loadUndo(saved)
	if len(got) != 1 || got[0].Latest == nil || !reflect.DeepEqual(s.undo.Entries(true), got) {
		t.Fatal("provenance size discarded accepted inverse")
	}
	if len(s.undo.At(true, 0).Bookmark.Label) == 0 {
		t.Fatal("payload was truncated")
	}
}

func TestUndoReceiptInvalidLinksPreserveOriginalPayload(t *testing.T) {
	a, s, _, _, _ := makeLinkedUndo(t, "favorite")
	c := s.undo.At(false, 0)
	for _, mode := range []string{"version", "payload", "identity", "effect", "latest"} {
		t.Run(mode, func(t *testing.T) {
			saved := c.Record()
			switch mode {
			case "version":
				saved.Origin.Version = 99
			case "payload":
				saved.Origin.PayloadKey = strings.Repeat("0", 64)
			case "identity":
				saved.ID = "bad/id"
			case "effect":
				saved.Origin.Effect = "file.selected"
			case "latest":
				saved.Latest = undo.CloneReference(saved.Origin)
				saved.Latest.CommandID = "history.redo"
				saved.Latest.Effect = "undo.applied"
			}
			got := loadUndo([]savedUndo{saved})
			if len(got) != 1 || undo.Key(got[0]) != undo.Key(c) {
				t.Fatal("invalid observation discarded valid inverse")
			}
			if mode == "latest" {
				if got[0].Latest != nil || got[0].Origin == nil {
					t.Fatal("latest validation damaged original")
				}
			} else if got[0].Origin != nil {
				t.Fatal("corrupt/future link accepted")
			}
		})
	}
	count := a.commands.Len()
	state := a.UIState()
	state.Repositories[0].Undo.NextUndo.Origin.CommandID = "mutated"
	if a.commands.Len() != count || s.undo.At(false, 0).Origin.CommandID == "mutated" {
		t.Fatal("pure query changed link")
	}
}

func TestUndoReceiptWorkspaceRoundTripKeepsDraftWithoutReplay(t *testing.T) {
	a, s, p, wait, _ := makeLinkedUndo(t, "favorite")
	readRun(t, a, wait, "history.undo", cmdexec.Empty{})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted undo draft"))
	a.commandPanel.State = a.commandPanel.WithVisibility(true, a.commandPanel.Session())
	a.commandPanel.State = a.commandPanel.WithForm("history.redo", a.commandPanel.Values())
	a.commandPanel.State = a.commandPanel.WithForm(a.commandPanel.ID(), map[string]string{})
	a.resume = &workspaceRuntime{input: workspace.NewInputs(map[string]inputPosition{}, "", nil, "")}
	data, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var w workspaceState
	if err = json.Unmarshal(data, &w); err != nil {
		t.Fatal(err)
	}
	before := undo.SaveEntries(s.undo.Entries(true))
	s.undo = undo.FromStacks[undoCommand](s.undo.Entries(false), loadUndo(w.Sessions[0].Redo))
	b := &App{prefs: a.prefs, sessions: workspacenav.Of(s), resume: &workspaceRuntime{panels: &w.Panels}}
	b.restorePanels()
	if !reflect.DeepEqual(before, undo.SaveEntries(s.undo.Entries(true))) || b.commandPanel.ID() != "history.redo" || b.commands.Len() != 0 || p.timeline.Draft().Text() != "unsubmitted undo draft" {
		t.Fatal("workspace restore replayed/lost undo or drafts")
	}
	// Schema and original input state are not converted into executable history.
	if w.Version != 2 {
		t.Fatal("unexpected workspace schema")
	}
}

func TestUndoReceiptLegacyFilterContextIsDerivedButTipsAndQueryProtected(t *testing.T) {
	a, p, _ := readingFixture(t)
	s := a.current()
	state := currentFilter(s, p)
	state.Context[2] = "old-displayed-file-revision"
	s.undo = undo.FromStacks[undoCommand](loadUndo([]savedUndo{{Kind: "filter", PageID: p.ID(), Worktree: p.repo.Path, Before: state, After: state}}), s.undo.Entries(true))
	if _, reason := a.undoReady(s, false); reason != "" {
		t.Fatal("derived legacy blob version blocked same query", reason)
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Path = "elsewhere"
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	if _, reason := a.undoReady(s, false); reason == "" {
		t.Fatal("derived compatibility bypassed changed conditions")
	}
	{
		nextQuery := p.timeline.Query()
		nextQuery.Path = state.Query.Path
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	p.installPageState(p.WithKind("revision"))
	{
		nextQuery := p.timeline.Query()
		nextQuery.Tips = []string{"new-scope"}
		p.timeline = p.timeline.WithQuery(nextQuery)
	}
	if _, reason := a.undoReady(s, false); reason == "" {
		t.Fatal("legacy compatibility bypassed query owner")
	}
}
