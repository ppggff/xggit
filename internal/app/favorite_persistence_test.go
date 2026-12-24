package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/workspacenav"
)

func coldFavoriteState(t *testing.T, a *App) *App {
	t.Helper()
	a.resume.store.Close()
	b := &App{}
	b.load()
	b.loadWorkspace()
	if b.resume == nil || b.resume.blocked || len(b.prefs.OpenSessions) != 1 || b.resume.store.HasPairedSnapshot() || len(b.commands.order) != 0 || b.openJob.Busy {
		t.Fatal("paired cold installation failed or replayed work", b.error)
	}
	t.Cleanup(func() { b.resume.store.Close() })
	return b
}

func TestFavoriteForwardPairedColdInstallKeepsPayloadOrderAndDraft(t *testing.T) {
	for _, mode := range []string{"add", "remove", "move"} {
		t.Run(mode, func(t *testing.T) {
			a, p, _ := readingFixture(t)
			s := a.current()
			for _, target := range []string{"a", "b"} {
				preferenceRun(t, a, "favorite.set", cmdexec.Args{Kind: "branch", Target: target, Enabled: cmdexec.Bool(true)})
			}
			p.draft = p.draft.WithText("unsubmitted favorite 草稿")
			beforePage, beforeUndo, beforeStars := pageSnapshot(p), saveUndo(s.undo.past), cmdkernel.Key(a.prefs.Stars)
			id := "favorite.set"
			args := cmdexec.Args{Kind: "branch", Target: "c", Enabled: cmdexec.Bool(true)}
			if mode == "remove" {
				args.Target, args.Enabled = "a", cmdexec.Bool(false)
			} else if mode == "move" {
				id = "favorite.move"
				args = cmdexec.Args{Kind: "branch", Target: "b", Direction: "first"}
			}
			v, err := a.resolveRepositoryPreference(id, args)
			if err != nil {
				t.Fatal(err)
			}
			plan, err := a.repositoryPreferencePlan(v)
			if err != nil {
				t.Fatal(err)
			}
			e := cmdexec.New(cmdexec.Result{Version: UICommandSchema, RequestID: newCommandRequestID(), CommandID: id}, nil, v)
			roots := len(a.commands.order)
			// Process loss at the real external-file boundary, before model/receipt.
			if err = a.persistForwardFavorite(e, plan); err != nil {
				t.Fatal(err)
			}
			if cmdkernel.Key(a.prefs.Stars) != beforeStars || !reflect.DeepEqual(beforeUndo, saveUndo(s.undo.past)) || len(a.commands.order) != roots {
				t.Fatal("private pair published a speculative model/root")
			}
			b := coldFavoriteState(t, a)
			saved := b.prefs.OpenSessions[0]
			if saved.Pages[0].Inputs.Text != beforePage.Inputs.Text || !reflect.DeepEqual(saved.Pages[0].Query, beforePage.Query) || saved.Pages[0].PageID != p.id || cmdkernel.Key(b.prefs.Stars) != cmdkernel.Key(plan.stored.Stars) {
				t.Fatal("pair lost applied/draft/target state")
			}
			if mode == "move" {
				if saved.GroupSort["收藏"].Order != "自定义顺序" || !reflect.DeepEqual(saved.Undo, beforeUndo) || b.prefs.Stars[s.repo.Identity()][0].Target != "b" {
					t.Fatal("move settings and repository order split")
				}
			} else {
				if len(saved.Undo) != len(beforeUndo)+1 || len(saved.Redo) != 0 {
					t.Fatal("pair lost actual inverse endpoint")
				}
				c := loadUndo(saved.Undo)[len(saved.Undo)-1]
				if c.origin != nil || c.latest != nil || c.id != plan.undo.id || undoPayloadKey(c) != undoPayloadKey(*plan.undo) {
					t.Fatal("recovery invented a receipt or changed real inverse payload")
				}
				// Install through the real snapshot interface, then explicitly invoke
				// the inverse. Installation itself performs no Git or command work.
				owner := &session{repo: p.repo, pages: workspacenav.Of(newPage(p.repo, "history", "history"))}
				b.sessions = workspacenav.Of(owner)
				b.restoreSession(owner, saved)
				b.refreshTheme()
				r := b.ExecuteUICommand(b.pageCommandRequest("history.undo", `{}`))
				if r.Status != "completed" || len(presentationFacts(r, "undo.applied")) != 1 || cmdkernel.Key(b.prefs.Stars) != beforeStars || owner.current().draft.Text() != p.draft.Text() {
					t.Fatal("recovered real payload was not executable", r.Status, r.Error)
				}
			}
			settings, err := os.ReadFile(prefPath())
			if err != nil {
				t.Fatal(err)
			}
			c := coldFavoriteState(t, b)
			again, err := os.ReadFile(prefPath())
			if err != nil || !bytes.Equal(settings, again) || c.prefs.OpenSessions[0].Pages[0].Inputs.Text != p.draft.Text() {
				t.Fatal("repeated installation replayed or lost draft", err)
			}
		})
	}
}

func TestFavoriteForwardPersistenceFailuresAndMissingEffectKeepOldState(t *testing.T) {
	for _, mode := range []string{"missing-store", "workspace", "settings", "effect"} {
		t.Run(mode, func(t *testing.T) {
			a, p, _ := readingFixture(t)
			ensureUndoStorage(t, a)
			preferenceRun(t, a, "favorite.set", cmdexec.Args{Kind: "branch", Target: "original", Enabled: cmdexec.Bool(true)})
			s := a.current()
			before, _ := os.ReadFile(prefPath())
			undo, stars, draft := saveUndo(s.undo.past), cmdkernel.Key(a.prefs.Stars), p.draft.Text()
			switch mode {
			case "missing-store":
				a.resume = nil
			case "workspace":
				if err := os.Chmod(workspacePath(), 0500); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { os.Chmod(workspacePath(), 0700) })
			case "settings":
				if err := os.Mkdir(prefPath()+".tmp", 0700); err != nil {
					t.Fatal(err)
				}
			case "effect":
				i := builtinCommandRegistry.byID["favorite.set"]
				d := builtinCommandRegistry.definitions[i]
				defer func() { builtinCommandRegistry.definitions[i] = d }()
				builtinCommandRegistry.definitions[i].contract.result = feature.ResultReader
			}
			r := a.ExecuteUICommand(a.pageExportRequest("favorite.set", cmdexec.Args{Kind: "branch", Target: "next", Enabled: cmdexec.Bool(true)}))
			after, _ := os.ReadFile(prefPath())
			if r.Status != "failed" || len(r.Receipts) != 0 || !bytes.Equal(before, after) || !reflect.DeepEqual(undo, saveUndo(s.undo.past)) || stars != cmdkernel.Key(a.prefs.Stars) || p.draft.Text() != draft {
				t.Fatal("failed preparation/save/contract split actual state", mode, r.Status, r.Error)
			}
		})
	}
}

func TestFavoriteForwardPublishedPrefixSurvivesWorkspaceSaveFailure(t *testing.T) {
	a, p, _ := readingFixture(t)
	ensureUndoStorage(t, a)
	dir := workspacePath()
	t.Cleanup(func() { os.Chmod(dir, 0700) })
	s := a.current()
	p.draft = p.draft.WithText("prefix preserved unsubmitted")
	v, err := a.resolveRepositoryPreference("favorite.set", cmdexec.Args{Kind: "branch", Target: "actual", Enabled: cmdexec.Bool(true)})
	if err != nil {
		t.Fatal(err)
	}
	e, err := a.newRepositoryPreferenceExecution(cmdexec.Result{Version: UICommandSchema, CommandID: v.id, RequestID: newCommandRequestID()}, v)
	if err != nil {
		t.Fatal(err)
	}
	d, _ := findCommand(v.id)
	contract := d.contract.info().Result
	e.Kernel.EffectContract = &contract
	a.commands.active = e
	a.captureExecutionReceipts(e)
	observe := e.Kernel.OnReceipt
	e.Kernel.OnReceipt = func(r cmdkernel.Receipt) {
		observe(r)
		if err := os.Chmod(workspacePath(), 0500); err != nil {
			t.Fatal(err)
		}
	}
	err = a.applyRepositoryPreference(e)
	a.commands.active = nil
	if err != nil {
		e.Fail("execution_failed", err.Error())
	}
	e.Kernel.FinishBody(nil)
	result := executionResult(e)
	if err == nil || result.Status != "failed" || len(result.Receipts) != 1 || len(s.undo.past) != 1 || len(a.prefs.Stars[s.repo.Identity()]) != 1 || !a.resume.store.HasPairedSnapshot() {
		t.Fatal("save failure discarded or hid actual published prefix", err)
	}
	if err = os.Chmod(workspacePath(), 0700); err != nil {
		t.Fatal(err)
	}
	b := coldFavoriteState(t, a)
	if len(b.prefs.Stars[s.repo.Identity()]) != 1 || len(b.prefs.OpenSessions[0].Undo) != 1 || b.prefs.OpenSessions[0].Pages[0].Inputs.Text != p.draft.Text() {
		t.Fatal("post-publication failure lost recoverable actual prefix")
	}
}

func TestFavoriteSequenceCheckpointContainsSynchronousOriginalStepEffect(t *testing.T) {
	a, p, _ := definitionFixture(t)
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"sync checkpoint","steps":[{"id":"saved","command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}},{"command":"ui.state"}]}`, p.commit.OID))
	i := builtinCommandRegistry.byID["favorite.set"]
	d := builtinCommandRegistry.definitions[i]
	defer func() { builtinCommandRegistry.definitions[i] = d }()
	original, checked := d.formalRoute.prepare, false
	builtinCommandRegistry.definitions[i].formalRoute.prepare = func(a *App, req UICommandRequest, args cmdexec.Args) (*preparedCommand, error) {
		prepared, err := original(a, req, args)
		if err != nil {
			return nil, err
		}
		apply := prepared.apply
		prepared.apply = func(a *App, e *cmdexec.Execution) error {
			if err := apply(a, e); err != nil {
				return err
			}
			data, err := os.ReadFile(filepath.Join(workspacePath(), "session.json"))
			var saved workspaceState
			if err != nil || json.Unmarshal(data, &saved) != nil || len(saved.Panels.CommandSequences) != 1 {
				t.Fatal("missing actual synchronous checkpoint", err)
			}
			run := saved.Panels.CommandSequences[0]
			if run.RequestID != e.Result.RootRequestID || run.Status != "accepted" || run.Completed != 0 || !run.HasEffects || len(run.Steps) != 1 || !run.Steps[0].Effect || run.Steps[0].RequestID != e.Result.RequestID || run.Steps[0].ParentID != e.Result.ParentRequestID || saved.Sessions[0].Undo[0].Origin == nil {
				t.Fatal("checkpoint preceded original step identity/actual receipt", run)
			}
			checked = true
			return nil
		}
		return prepared, nil
	}
	r := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
	if r.Status != "completed" || !checked || sequenceView(t, r).Completed != 2 {
		t.Fatal("synchronous leaf checkpoint not verified", r.Status, r.Error)
	}
}

func TestFavoriteSequencePairRetainsInterruptedExternalPrefixWithoutReceipt(t *testing.T) {
	a, p, _ := definitionFixture(t)
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"interrupted favorite","steps":[{"id":"saved","command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}},{"command":"ui.state"}]}`, p.commit.OID))
	i := builtinCommandRegistry.byID["favorite.set"]
	d := builtinCommandRegistry.definitions[i]
	defer func() { builtinCommandRegistry.definitions[i] = d }()
	original := d.formalRoute.prepare
	builtinCommandRegistry.definitions[i].formalRoute.prepare = func(a *App, req UICommandRequest, args cmdexec.Args) (*preparedCommand, error) {
		prepared, err := original(a, req, args)
		if err != nil {
			return nil, err
		}
		prepared.apply = func(a *App, e *cmdexec.Execution) error {
			plan, err := a.repositoryPreferencePlan(preferencesOf(e))
			if err != nil {
				return err
			}
			if err = a.persistForwardFavorite(e, plan); err != nil {
				return err
			}
			return fmt.Errorf("simulated process loss before model publication")
		}
		return prepared, nil
	}
	r := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
	if r.Status == "completed" || len(a.current().undo.past) != 0 || len(a.prefs.Stars[a.current().repo.Identity()]) != 0 {
		t.Fatal("fixture published speculative favorite", r.Status)
	}
	b := coldFavoriteState(t, a)
	if b.resume.panels == nil || len(b.resume.panels.CommandSequences) != 1 {
		t.Fatal("pair lost original sequence identity")
	}
	b.restoreSequences(b.resume.panels.CommandSequences)
	run := b.sequenceState().Runs[0]
	if run.Status != "interrupted" || run.Completed != 0 || !run.HasEffects || len(run.Steps) != 1 || !run.Steps[0].Effect || run.Steps[0].RequestID == "" || len(b.prefs.OpenSessions[0].Undo) != 1 {
		t.Fatal("external prefix lost or fabricated completion", run)
	}
}

func TestFavoritePairedSettingsSyncFailureRetainsColdRecovery(t *testing.T) {
	if os.Geteuid() <= 0 {
		t.Skip("requires POSIX directory permissions and an unprivileged user")
	}
	a, _, _ := readingFixture(t)
	ensureUndoStorage(t, a)
	preferenceRun(t, a, "favorite.set", cmdexec.Args{Kind: "branch", Target: "before", Enabled: cmdexec.Bool(true)})
	s := a.current()
	bytesBefore, err := os.ReadFile(prefPath())
	if err != nil {
		t.Fatal(err)
	}
	starsBefore := cmdkernel.Key(a.prefs.Stars)
	dir := filepath.Dir(prefPath())
	if err = os.Chmod(dir, 0300); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0700) })
	args := cmdexec.Args{Kind: "branch", Target: "after", Enabled: cmdexec.Bool(true)}
	r := a.ExecuteUICommand(a.pageCommandRequest("favorite.set", string(cmdexec.EncodeArgs(args))))
	if r.Status != "failed" || !a.resume.blocked || !a.resume.store.HasPairedSnapshot() ||
		cmdkernel.Key(a.prefs.Stars) != starsBefore || len(s.undo.past) != 1 {
		t.Fatalf("uncertain settings durability published or discarded recovery evidence: %+v", r)
	}
	if data, err := os.ReadFile(prefPath()); err != nil || bytes.Equal(data, bytesBefore) {
		t.Fatalf("failure did not happen after settings replacement: %v", err)
	}
	if err = a.checkpoint(true); err == nil || !a.resume.store.HasPairedSnapshot() {
		t.Fatalf("blocked workspace allowed a stale checkpoint or removed the journal: %v", err)
	}
	if err = os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	b := coldFavoriteState(t, a)
	if got := b.prefs.Stars[s.repo.Identity()]; len(got) != 2 || got[1].Target != "after" || len(b.prefs.OpenSessions[0].Undo) != 2 {
		t.Fatalf("cold recovery split settings and undo stack: %+v", got)
	}
}
