package app

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
	"xggit/internal/feature/detail"

	"xggit/internal/cmdexec"
	"xggit/internal/detailread"
	"xggit/internal/gitread"
)

func TestWorkspaceReadMissingExecutionPreservesExistingWork(t *testing.T) {
	a, p, _ := readingFixture(t)
	canceled := 0
	p.primaryJob = cmdexec.Slot{Busy: true, Seq: 41, Cancel: func() { canceled++ }}
	p.detailJob = cmdexec.Slot{Busy: true, Seq: 43, Cancel: func() { canceled++ }}
	p.fileJob = cmdexec.Slot{Busy: true, Seq: 47, Cancel: func() { canceled++ }}
	model, path, roots := p.fileBody.Model(), p.currentPath, len(a.commands.order)
	a.history(a.current(), p, false)
	a.readCommandDetail(nil, p)
	a.openJob.Seq = 99
	a.readRepositoryHistory(&repositorySnapshotRead{generation: 99}, a.current(), p)
	a.readSnapshotHistoryDetail(&historyReadPlan{owner: a.current(), page: p, repo: p.repo, guard: a.historyOwnerGuard(a.current(), p), generation: p.primaryJob.Seq, snapshot: true, installed: true})
	observation := testUICommandExecution(t, "ui.state")
	observation = cmdexec.New(observation.Result, observation.Kernel, &readLifecycleIntent{})
	observation.Observation = true
	a.commands.active = observation
	a.history(a.current(), p, false)
	a.commands.active = nil
	if a.error == "" || canceled != 0 || !p.primaryJob.Busy || !p.detailJob.Busy || !p.fileJob.Busy || p.primaryJob.Seq != 41 || p.detailJob.Seq != 43 || p.fileJob.Seq != 47 || p.fileBody.Model() != model || p.currentPath != path || len(a.commands.order) != roots {
		t.Fatal("missing formal contract canceled or published existing work", a.error, canceled)
	}
}

func TestHistorySnapshotDiscardsRuntimeIntentWithoutReplayOrMRU(t *testing.T) {
	a, p, _ := readingFixture(t)
	owner := a.current()
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted restored draft").WithFilter(gitread.HistoryFilter{Path: "unsubmitted/path"}))
	saved := capturePage(p)
	before, _ := json.Marshal([]any{a.prefs.NavigatorRecent, a.prefs.Recent, a.prefs.Searches})
	roots, visits, index := len(a.commands.order), len(owner.navigation.visits), owner.navigation.index
	// Runtime continuation intent is never saved or resumed with a reading.
	p.searchAdvance, p.recordSearch, p.recordReadingVisit, p.recordHistoryVisit = true, true, true, true
	p.awaitRestore(&saved)
	q := fileSelectionQueue(a)
	a.readRestoredPage(owner, p)
	deadline := time.After(15 * time.Second)
	for p.primaryJob.Busy || p.detailJob.Busy || p.fileJob.Busy || p.treeJob.Busy {
		select {
		case apply := <-q:
			apply()
		case <-deadline:
			t.Fatal("snapshot history/detail did not settle", a.error, p.primaryJob.Err, p.detailJob.Err)
		}
	}
	after, _ := json.Marshal([]any{a.prefs.NavigatorRecent, a.prefs.Recent, a.prefs.Searches})
	if len(a.commands.order) != roots || !reflect.DeepEqual(before, after) || len(owner.navigation.visits) != visits || owner.navigation.index != index || p.commit.OID != saved.Commit || p.currentPath != saved.CurrentPath || p.listTarget() != nil || p.timeline.Draft().Text() != "unsubmitted restored draft" || p.timeline.Draft().Filter().Path != "unsubmitted/path" || p.searchAdvance {
		t.Fatal("snapshot continued an old intent, lost reading/draft, or recorded a new visit", a.error, p.commit.OID, p.currentPath)
	}
}

func TestHistorySearchNavigationPublishesSelectionInOriginalExecution(t *testing.T) {
	for _, mode := range []string{"loaded", "next-window", "body-failure"} {
		t.Run(mode, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			a.prefs.HistoryBatch = 8
			if mode == "next-window" {
				a.prefs.HistoryBatch = 1
				a.prefs.AutoHistoryLimit = 0
			}
			readRun(t, a, wait, "history.search", cmdexec.Args{Query: cmdexec.Text("First|Second"), Kind: "message", Regexp: cmdexec.Bool(true)})
			if mode == "next-window" && (!p.timeline.More() || p.timeline.Len() != 1) {
				t.Fatal("fixture did not require the original window continuation")
			}
			if mode == "body-failure" {
				a.prefs.GitExecutable = "/definitely/missing/xggit-navigation-git"
			}
			roots := len(a.commands.order)
			result := wait(a.ExecuteUICommand(a.pageCommandRequest("search.navigate", `{"direction":"next"}`)))
			facts := presentationFacts(result, "history.selection.applied")
			if len(a.commands.order) != roots+1 || len(facts) != 1 || len(facts[0].After.ObjectIDs) != 1 || facts[0].After.ObjectIDs[0] != p.commit.OID || p.commit.Subject() != "First" || p.timeline.Selected().Len() != 1 || !p.timeline.Selected().Has(p.commit.OID) || p.timeline.Row() != 1 {
				t.Fatal("history navigation lost its actual selection or original root", result.Status, result.Error, facts, p.commit.Subject(), p.timeline.Row())
			}
			for _, receipt := range result.Receipts {
				if receipt.ExecutionID != result.RequestID {
					t.Fatal("continuation published under an unrelated execution")
				}
			}
			if mode == "body-failure" {
				if result.Status != "failed" || len(presentationFacts(result, "page.body.ready")) != 0 || len(result.Receipts) < 1 {
					t.Fatal("failed detail fabricated success or lost actual selection prefix", result.Status, result.Error)
				}
			} else if result.Status != "completed" || !p.hasDiff() {
				t.Fatal("original selection/detail did not complete", result.Status, result.Error)
			}
			if mode == "next-window" && (len(result.Tasks) < 2 || len(presentationFacts(result, "page.body.ready")) < 1) {
				t.Fatal("window continuation did not retain its real tasks and results", result)
			}
		})
	}
}

func snapshotDetailCandidateForTest(t *testing.T, a *App, p *page) (*detailReadPlan, detailReadResult) {
	t.Helper()
	plan, err := a.prepareDetailRead(p, nil)
	if err != nil {
		t.Fatal(err)
	}
	plan.snapshot = true
	plan.resources = a.snapshotReadResources(p.repo.Location())
	if plan.resources.err != nil || plan.resources.binding == nil {
		t.Fatal("missing actual fixture binding", plan.resources.err)
	}
	plan.generation = plan.job.Seq
	p.detail.begin(p.detail.next, plan.generation)
	a.taskBinding = plan.resources.binding // Simulate only the original accepted completion context.
	ctx := gitread.WithBinding(t.Context(), plan.resources.binding)
	data, err := detailread.Files(ctx, plan.repo, plan.ListRequest)
	if err != nil {
		t.Fatal(err)
	}
	result := detailReadResult{Result: detail.Result{Files: data.Files, SelectedFile: data.Chosen}}
	if result.SelectedFile.Path != "" {
		result.Content, result.ContentError = readFilePolicy(ctx, plan.repo, plan.Comparison, plan.Mode, plan.Side, plan.Scope, result.SelectedFile, gitread.MaxBlob, false, a)
		if result.ContentError != nil {
			t.Fatal(result.ContentError)
		}
	}
	return plan, result
}

func TestDetailSnapshotResultRejectsLateTargetsAndConsumesOnlyOnce(t *testing.T) {
	for _, change := range []string{"once", "rediscovery", "page", "repository", "selection", "pending", "generation", "binding", "full", "closing", "payload", "payload-repository"} {
		t.Run(change, func(t *testing.T) {
			a, p, _ := readingFixture(t)
			plan, result := snapshotDetailCandidateForTest(t, a, p)
			model, path, version, roots := p.fileBody.Model(), p.currentPath, p.bodyDocumentVersion, len(a.commands.order)
			switch change {
			case "page":
				replacement := *p
				replacement.commandInstance++
				for i, candidate := range a.current().pages.All() {
					if candidate == p {
						a.current().pages.Replace(i, &replacement)
					}
				}
			case "rediscovery", "repository":
				replacement := *p.repo
				if change == "repository" {
					replacement.Common += "/different-repository"
				}
				p.repo = &replacement
			case "selection":
				p.timeline = p.timeline.Adding("another")
				p.timeline = p.timeline.Removing("another")
			case "pending":
				mode := 1
				p.detail.next.mode = &mode
			case "generation":
				plan.job.Seq++
			case "binding":
				a.taskBinding = nil
			case "full":
				p.fileBody = p.fileBody.WithFull(!p.fileBody.Full())
			case "closing":
				a.closing = true
			case "payload":
				result.Content.Binding = nil
			case "payload-repository":
				otherRequestRepo := *plan.repo
				result.Content.Repo = &otherRequestRepo
			}
			installed := a.installSnapshotDetailResult(plan, result)
			if change == "once" || change == "rediscovery" {
				if !installed || p.bodyDocumentVersion <= version || p.currentPath != result.SelectedFile.Path {
					t.Fatal("actual snapshot result did not install")
				}
				body, installedVersion, outcome := p.fileBody.Model(), p.bodyDocumentVersion, plan.job.Result
				if a.installSnapshotDetailResult(plan, result) || p.fileBody.Model() != body || p.bodyDocumentVersion != installedVersion || plan.job.Result != outcome {
					t.Fatal("duplicate snapshot replayed or relabeled its consumed result")
				}
			} else if installed || p.fileBody.Model() != model || p.currentPath != path || p.bodyDocumentVersion != version {
				t.Fatal("late or mismatched result changed the old or replacement document")
			}
			if len(a.commands.order) != roots {
				t.Fatal("snapshot result created a user root")
			}
		})
	}
}
