package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
)

func bodyFacts(r cmdexec.Result) []bodySummary {
	var out []bodySummary
	for _, receipt := range r.Receipts {
		for _, effect := range receipt.Effects {
			if feature.BodyFact.In(effect.After) != nil {
				out = append(out, *feature.BodyFact.In(effect.After))
			}
		}
	}
	return out
}

func TestPageBodyPublicationsRealGitAndDetachedResults(t *testing.T) {
	for _, id := range []string{"history.search", "file.blame", "code.search", "artifact.open", "workspace.open"} {
		t.Run(id, func(t *testing.T) {
			a, p, wait := readingFixture(t)
			args := historyExample{}
			want := "history"
			switch id {
			case "file.blame":
				args.Path, args.Revision, want = "README.md", p.repo.Head, "blame"
			case "code.search":
				args.Query, want = cmdexec.Text("new"), "search"
			case "artifact.open":
				args.Kind, want = "diff", "artifact"
			case "workspace.open":
				os.WriteFile(filepath.Join(p.repo.Path, "other.txt"), []byte("body fixture\n"), 0600)
				want = "detail"
			default:
				args.Query, args.Kind = cmdexec.Text(""), "commit"
			}
			baseline := viewerFingerprint(t, p.repo.Path)
			r := readRun(t, a, wait, id, args)
			bodies := bodyFacts(r)
			found := false
			for _, body := range bodies {
				found = found || body.Kind == want && body.Status == "ready"
			}
			if !found || !reflect.DeepEqual(baseline, viewerFingerprint(t, p.repo.Path)) {
				t.Fatal("missing actual body or modified repository", bodies)
			}
			for _, receipt := range r.Receipts {
				for _, effect := range receipt.Effects {
					if feature.BodyFact.In(effect.After) != nil {
						feature.BodyFact.In(effect.After).Path = "external"
					}
				}
			}
			copy, _ := a.UICommandResult(r.RequestID)
			for _, body := range bodyFacts(copy) {
				if body.Path == "external" {
					t.Fatal("body result alias")
				}
			}
			if id == "code.search" {
				context := false
				for _, b := range bodies {
					context = context || b.Kind == "search-context" && b.Path != "" && b.Count > 0
				}
				if !context {
					t.Fatal("search context was not part of completion", bodies)
				}
			}
		})
	}
}

func TestPageBodyFailureAndRetiredPublication(t *testing.T) {
	a, p, wait := readingFixture(t)
	r := wait(a.ExecuteUICommand(a.pageCommandRequest("code.search", `{"query":"[","regexp":true}`)))
	if r.Status != "failed" || !reflect.DeepEqual(bodyFacts(r), []bodySummary{{Kind: "search", Status: "failed", Revision: p.repo.Head}}) {
		t.Fatal("failed read was not an explicit body failure", r.Status, bodyFacts(r))
	}
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	queue := fileSelectionQueue(a)
	r = a.ExecuteUICommand(a.pageCommandRequest("file.blame", string(cmdexec.EncodeArgs(tabExample{Path: "README.md", Revision: p.repo.Head}))))
	q := a.current().current()
	if q == p || q.Kind() != "blame" {
		t.Fatal("missing pending blame")
	}
	// Closing a source/target retires the worker before its queued publication.
	readRun(t, a, waitReadQueue(a, queue, t), "page.close", cmdexec.Address{Page: q.ID()})
	r = waitReadLifecycle(t, a, queue, r)
	if r.Status != "canceled" || len(bodyFacts(r)) != 0 || len(q.blame.Lines()) != 0 {
		t.Fatal("retired body published", r.Status, bodyFacts(r))
	}
}

func waitReadQueue(a *App, q chan func(), t *testing.T) func(cmdexec.Result) cmdexec.Result {
	return func(r cmdexec.Result) cmdexec.Result { return waitReadLifecycle(t, a, q, r) }
}

func TestReadingConfigurationCommandsRestoreAndRejectPurely(t *testing.T) {
	a, p, wait := readingFixture(t)
	readRun(t, a, wait, "comparison.configure", compareExample{IgnoreSpace: cmdexec.Bool(true)})
	if !p.Comparison().IgnoreSpace {
		t.Fatal("ignore whitespace not applied")
	}
	saved := capturePage(p)
	data, _ := json.Marshal(saved)
	var copy savedPage
	json.Unmarshal(data, &copy)
	restored := newPage(p.repo, "restored", p.Kind())
	applyPageInputs(restored, copy)
	if restored.Comparison() != p.Comparison() || restored.info.Parent() != p.info.Parent() || restored.Scope() != p.Scope() {
		t.Fatal("comparison configuration was not persisted")
	}
	before := a.UIState().Token
	r := a.ExecuteUICommand(a.pageCommandRequest("comparison.configure", `{"scope":"staged"}`))
	if r.Status != "rejected" || a.UIState().Token != before || !p.Comparison().IgnoreSpace {
		t.Fatal("rejected configuration mutated model", r)
	}
	readRun(t, a, wait, "history.order", historyMenuInput{Sort: "topo"})
	if p.timeline.Query().Order != "topo" {
		t.Fatal("order not applied")
	}
	readRun(t, a, wait, "history.filter.add", historyMenuInput{Path: "README.md"})
	var key string
	for _, c := range p.timeline.PageFilters(p.Kind(), english.Text(nil)) {
		if len(c.Key) > 7 && c.Key[:7] == "filter:" {
			key = c.Key
		}
	}
	if key == "" {
		t.Fatal("missing condition identity")
	}
	readRun(t, a, wait, "history.condition.remove", historyMenuInput{Target: key})
	if len(p.timeline.Query().Filters) != 0 {
		t.Fatal("condition not removed")
	}
	for _, id := range []string{"comparison.configure", "history.order", "history.condition.remove"} {
		openTestPanel(t, a, "commands.open", formExample{Target: id})
		a.commandPanel.State = a.commandPanel.WithField("page", "unsubmitted page")
		b := &App{prefs: defaults()}
		b.restoreCommandPanel(a.snapshotCommandPanel())
		if b.commandPanel.ID() != id || b.commandPanel.Value("page") != "unsubmitted page" || b.commands.Len() != 0 {
			t.Fatal("form recovery replayed", id)
		}
	}
}

func TestReadingConfigurationWorkingAndStashScopes(t *testing.T) {
	a, p, wait := readingFixture(t)
	creationStash(t, a, p)
	readRun(t, a, wait, "stash.open", tabExample{Target: a.current().stashes[0].Name})
	stash := a.current().current()
	readRun(t, a, wait, "comparison.configure", compareExample{IgnoreSpace: cmdexec.Bool(true)})
	r := readRun(t, a, wait, "comparison.configure", compareExample{Part: "staged"})
	if stash.info.Part() != 1 || !stash.Comparison().IgnoreSpace || feature.ConfigurationFact.In(r.Receipts[0].Effects[0].After).Part != 1 {
		t.Fatal("stash configuration/receipt incorrect")
	}
	saved := capturePage(stash)
	if saved.StashPart != 1 || saved.Comparison != stash.Comparison() {
		t.Fatal("stash state not saved")
	}
	readRun(t, a, wait, "workspace.open", cmdexec.Empty{})
	w := a.current().current()
	for _, scope := range []string{"staged", "unstaged", "untracked", "conflicts", "all"} {
		readRun(t, a, wait, "comparison.configure", compareExample{Scope: scope})
		if w.Scope() != scope || capturePage(w).Scope != scope {
			t.Fatal(scope)
		}
	}
	// Query metadata is detached and includes all available named stash parts.
	v := a.UIState()
	for _, page := range v.Repositories[0].Pages {
		if page.ID == stash.ID() && (page.ComparisonOptions == nil || page.ComparisonOptions.Part != "staged") {
			t.Fatal("stash options unavailable")
		}
	}
}

func TestReadingConfigurationMergeParentAndBackgroundOwnership(t *testing.T) {
	a, p, wait := readingFixture(t)
	s := a.current()
	dir, branch := p.repo.Path, p.repo.Branch
	creationGit(t, dir, "switch", "-c", "k2l-side", "HEAD~1")
	os.WriteFile(filepath.Join(dir, "side.txt"), []byte("side fixture\n"), 0600)
	creationGit(t, dir, "add", "side.txt")
	creationGit(t, dir, "commit", "-m", "Side")
	creationGit(t, dir, "switch", branch)
	creationGit(t, dir, "merge", "--no-ff", "k2l-side", "-m", "Merge fixture")
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	readRun(t, a, wait, "history.search", historyMenuInput{Kind: "commit", Query: cmdexec.Text("")})
	readRun(t, a, wait, "history.select", historyChoiceInput{Mode: "replace", Commits: []string{p.repo.Head}})
	if p.ParentCount() != 2 {
		t.Fatal("not a real merge fixture")
	}
	baseline := viewerFingerprint(t, dir)
	readRun(t, a, wait, "comparison.configure", compareExample{Parent: "2"})
	if p.info.Parent() != 1 || p.Comparison().Old != p.Commit().Parents[1] || a.UIState().Repositories[0].Pages[0].ComparisonOptions.Parent != 2 {
		t.Fatal("merge parent did not apply")
	}
	other := newPage(p.repo, "background fixture", "compare")
	s.pages.Append(other)
	s.pages.SelectAt(1)
	s.workJob.Busy, s.locateJob.Busy = true, true
	readRun(t, a, wait, "comparison.configure", compareExample{Page: p.ID(), IgnoreSpace: cmdexec.Bool(true)})
	if s.current() != other || !s.workJob.Busy || !s.locateJob.Busy || !p.Comparison().IgnoreSpace {
		t.Fatal("background configuration interfered with foreground")
	}
	if !reflect.DeepEqual(baseline, viewerFingerprint(t, dir)) {
		t.Fatal("configuration changed repository")
	}
	s.workJob.Stop()
	s.locateJob.Stop()
	// Restore the saved parent/IgnoreSpace and unsubmitted inputs by readonly
	// rebuild, with no new command execution or visit.
	saved := capturePage(p)
	saved.SearchText = "unsubmitted parent draft"
	saved.Inputs.Text = saved.SearchText
	q := newPage(p.repo, "cold merge", "history")
	saved.PageID = q.ID()
	applyPageInputs(q, saved)
	q.awaitRestore(&saved)
	s.pages.Append(q)
	count := a.commands.Len()
	queue := fileSelectionQueue(a)
	a.readRestoredPage(s, q)
	for q.primaryJob.Busy || q.detailJob.Busy || q.fileJob.Busy || q.parkedReading() != nil {
		fileSelectionApply(t, queue)
	}
	if a.commands.Len() != count || q.info.Parent() != 1 || !q.Comparison().IgnoreSpace || q.timeline.Draft().Text() != saved.SearchText {
		t.Fatalf("merge recovery: commands %d/%d parent %d ignore %t draft %q/%q", a.commands.Len(), count, q.info.Parent(), q.Comparison().IgnoreSpace, q.timeline.Draft().Text(), saved.SearchText)
	}
}

func TestPageBodyEmptyHistoryClearsModelAndRestoringConfigRejects(t *testing.T) {
	a, p, wait := readingFixture(t)
	r := readRun(t, a, wait, "history.search", historyMenuInput{Kind: "message", Query: cmdexec.Text("K2-L no matching commit")})
	if p.timeline.Len() != 0 || p.CommitID() != "" || p.CurrentPath() != "" || p.timeline.Selected().Len() != 0 {
		t.Fatal("empty history retained old selection")
	}
	last := r.Receipts[len(r.Receipts)-1].Effects[0]
	if feature.BodyFact.In(last.After) == nil || feature.BodyFact.In(last.After).Kind != "history" || feature.LifecycleFact.In(last.After).Revision != "" || feature.LifecycleFact.In(last.After).Path != "" {
		t.Fatal("empty body fact retained old identity", last)
	}
	p.awaitList(new(savedPage))
	before, generation := a.UIState().Token, p.primaryJob.Seq
	for _, request := range []UICommandRequest{commandRequest("history.order", `{"sort":"topo"}`), commandRequest("history.condition.remove", `{"target":"all"}`)} {
		r := a.ExecuteUICommand(request)
		if r.Status != "rejected" || a.UIState().Token != before || p.primaryJob.Seq != generation {
			t.Fatal("restoring inputs were changed", r)
		}
	}
	p.primary = p.primary.Clear()
}
