package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	undostack "xggit/internal/feature/undo"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/favorites"
	"xggit/internal/workspacenav"
)

func coldFavoriteState(t *testing.T, a *App) *App {
	t.Helper()
	a.resume.store.Close()
	b := &App{}
	b.load()
	b.loadWorkspace()
	if b.resume == nil || b.resume.blocked || len(b.prefs.OpenSessions) != 1 || b.resume.store.HasPairedSnapshot() || b.commands.Len() != 0 || b.openJob.Busy {
		t.Fatal("paired cold installation failed or replayed work", b.error)
	}
	t.Cleanup(func() { b.resume.store.Close() })
	return b
}

// favoritesThrough lets a test stand between the favorites and the application
// until it ends.
func favoritesThrough(t *testing.T, wrap func(favorites.Host) favorites.Host) {
	t.Helper()
	bound := bindFeature(favorites.Feature(), func(c availabilityContext) favorites.Host { return wrap(c.favoritesHost()) })
	for _, c := range bound.commands {
		i := builtinCommandRegistry.byID[c.ID]
		old := builtinCommandRegistry.definitions[i]
		t.Cleanup(func() { builtinCommandRegistry.definitions[i] = old })
		builtinCommandRegistry.definitions[i].formalRoute.prepare = c.route.prepare
	}
}

// lostFavorites ends the process after the files are written, before the
// application shows the change.
type lostFavorites struct {
	favorites.Host
	saved *favorites.Change
}

func (h lostFavorites) Save(e *cmdexec.Execution, c favorites.Change) (func(), error) {
	*h.saved = c
	if _, err := h.Host.Save(e, c); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("simulated process loss before model publication")
}

type unsettledFavorites struct {
	favorites.Host
	before func()
}

func (h unsettledFavorites) Settle() error {
	h.before()
	return h.Host.Settle()
}

func TestFavoriteForwardPairedColdInstallKeepsPayloadOrderAndDraft(t *testing.T) {
	for _, mode := range []string{"add", "remove", "move"} {
		t.Run(mode, func(t *testing.T) {
			a, p, _ := readingFixture(t)
			s := a.current()
			for _, target := range []string{"a", "b"} {
				preferenceRun(t, a, "favorite.set", preferenceExample{Kind: "branch", Target: target, Enabled: cmdexec.Bool(true)})
			}
			p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted favorite 草稿"))
			beforePage, beforeUndo, beforeStars := pageSnapshot(p), undostack.SaveEntries(s.undo.Entries(false)), cmdkernel.Key(a.prefs.Stars)
			id := "favorite.set"
			args := referenceMenuInput{Kind: "branch", Target: "c", Enabled: cmdexec.Bool(true)}
			if mode == "remove" {
				args.Target, args.Enabled = "a", cmdexec.Bool(false)
			} else if mode == "move" {
				id = "favorite.move"
				args = referenceMenuInput{Kind: "branch", Target: "b", Direction: "first"}
			}
			var saved favorites.Change
			beforeRequests := a.commands.Len()
			favoritesThrough(t, func(h favorites.Host) favorites.Host { return lostFavorites{h, &saved} })
			r := a.ExecuteUICommand(a.pageCommandRequest(id, string(cmdexec.EncodeArgs(args))))
			if r.Status != "failed" || !strings.Contains(r.Error.Message, "simulated process loss") || len(r.Receipts) != 0 || cmdkernel.Key(a.prefs.Stars) != beforeStars || !reflect.DeepEqual(beforeUndo, undostack.SaveEntries(s.undo.Entries(false))) {
				t.Fatal("private pair published a speculative model", r.Status, r.Error)
			}
			if a.commands.Len() != beforeRequests+1 || a.commands.LatestID() != r.RequestID {
				t.Fatal("saving the private pair started a second command")
			}
			change := saved
			b := coldFavoriteState(t, a)
			restored := b.prefs.OpenSessions[0]
			if restored.Pages[0].Inputs.Text != beforePage.Inputs.Text || !reflect.DeepEqual(restored.Pages[0].Query, beforePage.Query) || restored.Pages[0].PageID != p.ID() || cmdkernel.Key(b.prefs.Stars[s.repo.Identity()]) != cmdkernel.Key(change.List) {
				t.Fatal("pair lost applied/draft/target state")
			}
			if mode == "move" {
				if restored.GroupSort["收藏"].Order != "自定义顺序" || !reflect.DeepEqual(restored.Undo, beforeUndo) || b.prefs.Stars[s.repo.Identity()][0].Target != "b" {
					t.Fatal("move settings and repository order split")
				}
			} else {
				if len(restored.Undo) != len(beforeUndo)+1 || len(restored.Redo) != 0 {
					t.Fatal("pair lost actual inverse endpoint")
				}
				c := loadUndo(restored.Undo)[len(restored.Undo)-1]
				if c.Origin != nil || c.Latest != nil || c.ID == "" || c.Bookmark != change.Undo.Bookmark || c.WasStarred != change.Undo.Present || c.StarIndex != change.Undo.Index {
					t.Fatal("recovery invented a receipt or changed real inverse payload")
				}
				// Install through the real snapshot interface, then explicitly invoke
				// the inverse. Installation itself performs no Git or command work.
				owner := &session{repo: p.repo, pages: workspacenav.Of(newPage(p.repo, "history", "history"))}
				b.sessions = workspacenav.Of(owner)
				b.restoreSession(owner, restored)
				b.refreshTheme()
				r = b.ExecuteUICommand(b.pageCommandRequest("history.undo", `{}`))
				if r.Status != "completed" || len(presentationFacts(r, "undo.applied")) != 1 || cmdkernel.Key(b.prefs.Stars) != beforeStars || owner.current().timeline.Draft().Text() != p.timeline.Draft().Text() {
					t.Fatal("recovered real payload was not executable", r.Status, r.Error)
				}
			}
			settings, err := os.ReadFile(prefPath())
			if err != nil {
				t.Fatal(err)
			}
			c := coldFavoriteState(t, b)
			again, err := os.ReadFile(prefPath())
			if err != nil || !bytes.Equal(settings, again) || c.prefs.OpenSessions[0].Pages[0].Inputs.Text != p.timeline.Draft().Text() {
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
			preferenceRun(t, a, "favorite.set", preferenceExample{Kind: "branch", Target: "original", Enabled: cmdexec.Bool(true)})
			s := a.current()
			before, _ := os.ReadFile(prefPath())
			undo, stars, draft := undostack.SaveEntries(s.undo.Entries(false)), cmdkernel.Key(a.prefs.Stars), p.timeline.Draft().Text()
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
			r := a.ExecuteUICommand(a.pageExportRequest("favorite.set", referenceMenuInput{Kind: "branch", Target: "next", Enabled: cmdexec.Bool(true)}))
			after, _ := os.ReadFile(prefPath())
			if r.Status != "failed" || len(r.Receipts) != 0 || !bytes.Equal(before, after) || !reflect.DeepEqual(undo, undostack.SaveEntries(s.undo.Entries(false))) || stars != cmdkernel.Key(a.prefs.Stars) || p.timeline.Draft().Text() != draft {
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
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("prefix preserved unsubmitted"))
	favoritesThrough(t, func(h favorites.Host) favorites.Host {
		return unsettledFavorites{h, func() {
			if err := os.Chmod(workspacePath(), 0500); err != nil {
				t.Fatal(err)
			}
		}}
	})
	result := a.ExecuteUICommand(a.pageCommandRequest("favorite.set", string(cmdexec.EncodeArgs(referenceMenuInput{Kind: "branch", Target: "actual", Enabled: cmdexec.Bool(true)}))))
	if result.Error == nil || !strings.Contains(result.Error.Message, "收藏已应用，保存配对会话失败") || result.Status != "failed" || len(result.Receipts) != 1 || s.undo.Len(false) != 1 || len(a.prefs.Stars[s.repo.Identity()]) != 1 || !a.resume.store.HasPairedSnapshot() {
		t.Fatal("save failure discarded or hid actual published prefix", result.Status, result.Error)
	}
	if err := os.Chmod(workspacePath(), 0700); err != nil {
		t.Fatal(err)
	}
	b := coldFavoriteState(t, a)
	if len(b.prefs.Stars[s.repo.Identity()]) != 1 || len(b.prefs.OpenSessions[0].Undo) != 1 || b.prefs.OpenSessions[0].Pages[0].Inputs.Text != p.timeline.Draft().Text() {
		t.Fatal("post-publication failure lost recoverable actual prefix")
	}
}

func TestFavoriteSequenceCheckpointContainsSynchronousOriginalStepEffect(t *testing.T) {
	a, p, _ := definitionFixture(t)
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"sync checkpoint","steps":[{"id":"saved","command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}},{"command":"ui.state"}]}`, p.CommitID()))
	i := builtinCommandRegistry.byID["favorite.set"]
	d := builtinCommandRegistry.definitions[i]
	defer func() { builtinCommandRegistry.definitions[i] = d }()
	original, checked := d.formalRoute.prepare, false
	builtinCommandRegistry.definitions[i].formalRoute.prepare = func(a *App, req UICommandRequest, args commandInput) (*preparedCommand, error) {
		prepared, err := original(a, req, args)
		if err != nil {
			return nil, err
		}
		apply := prepared.run
		prepared.run = func(a *App, e *cmdexec.Execution) error {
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
	id := saveSequence(t, a, fmt.Sprintf(`{"name":"interrupted favorite","steps":[{"id":"saved","command":"favorite.set","arguments":{"kind":"commit","target":%q,"enabled":true}},{"command":"ui.state"}]}`, p.CommitID()))
	var saved favorites.Change
	favoritesThrough(t, func(h favorites.Host) favorites.Host { return lostFavorites{h, &saved} })
	r := a.ExecuteUICommand(a.pageCommandRequest(id, `{}`))
	if r.Status == "completed" || a.current().undo.Len(false) != 0 || len(a.prefs.Stars[a.current().repo.Identity()]) != 0 {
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
	preferenceRun(t, a, "favorite.set", preferenceExample{Kind: "branch", Target: "before", Enabled: cmdexec.Bool(true)})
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
	args := referenceMenuInput{Kind: "branch", Target: "after", Enabled: cmdexec.Bool(true)}
	r := a.ExecuteUICommand(a.pageCommandRequest("favorite.set", string(cmdexec.EncodeArgs(args))))
	if r.Status != "failed" || !a.resume.blocked || !a.resume.store.HasPairedSnapshot() ||
		cmdkernel.Key(a.prefs.Stars) != starsBefore || s.undo.Len(false) != 1 {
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
