package app

import (
	"fmt"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/blame"
	"xggit/internal/feature/search"
	"xggit/internal/feature/tag"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/readwait"
)

// A finished execution cannot start a read. The read another execution runs in
// the same slot, and what the page waits for, stay as they are.
func TestRefusedPageReadLeavesTheSlotToItsOwner(t *testing.T) {
	a, _, _ := blameFixture(t)
	s := a.current()
	closed := a.commands.Execution(a.commands.LatestID())
	if closed.Kernel.Running() {
		t.Fatal("fixture execution still runs")
	}
	pageOf := func(kind string) *page {
		p := newPage(s.repo, kind, pagekind.Kind(kind))
		p.installPageState(p.WithRevision(s.repo.Head))
		s.pages.Append(p)
		return p
	}
	resources := func(slot *cmdexec.Slot, p *page) taskResources { return a.repositoryTaskResources(nil, slot, p.repo) }
	for name, start := range map[string]func() *pageRead{
		"tag": func() *pageRead {
			plan, err := a.prepareTagRead(pageOf("tag"), closed)
			if err != nil {
				t.Fatal(err)
			}
			plan.resources = resources(plan.slot, plan.page)
			return own(t, &plan.pageRead, func() { a.beginTagRead(plan, nil) })
		},
		"search": func() *pageRead {
			p := pageOf("search")
			plan := a.newSearchRead(s, p, closed, search.Target{Query: search.Query{Text: "text"}})
			plan.resources = resources(plan.slot, plan.page)
			return own(t, &plan.pageRead, func() { a.beginSearchRead(plan, nil) })
		},
		"search context": func() *pageRead {
			p := pageOf("search")
			showMatches(p, search.Query{Text: "text"}, gitread.Match{Path: "README.md", Line: 1})
			wanted, _ := p.search.Unread(p.SourceRevision())
			plan := &nearbyRead{pageRead: a.newPageRead(s, p, &p.searchJob, closed), wanted: wanted}
			plan.resources = resources(plan.slot, p)
			return own(t, &plan.pageRead, func() { a.beginNearbyRead(plan, a.commands.activeTask) })
		},
		"file": func() *pageRead {
			plan, err := a.prepareFileBodyRead(pageOf("commit"), closed, "file", gitread.File{Path: "README.md"}, 1)
			if err != nil {
				t.Fatal(err)
			}
			plan.resources = resources(plan.slot, plan.page)
			return own(t, &plan.pageRead, func() { a.beginFileBodyRead(plan, nil) })
		},
		"blame": func() *pageRead {
			p := pageOf("blame")
			p.installPageState(p.WithPath("README.md"))
			read := a.newPageRead(s, p, &p.primaryJob, closed)
			read.resources = resources(&p.primaryJob, p)
			return own(t, &read, func() {
				a.beginBlameRead(read, nil, blame.Target{Location: p.repo.Location(), Revision: p.SourceRevision(), Path: p.CurrentPath()})
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			read := start()
			p := read.page
			if read.generation != 0 || read.task != nil || read.current(a) {
				t.Fatal("refused read took over the running one", read.generation)
			}
			if p.blame.Phase() != readwait.Idle || p.primary.Phase() != readwait.Idle {
				t.Fatal("page waits for a read that never started")
			}
			if read.discard() || read.slot.Result != "running" {
				t.Fatal("refused read discarded the running one", read.slot.Result)
			}
			read.slot = &cmdexec.Slot{Result: "unused"}
			if read.discard() || read.slot.Result != "unused" {
				t.Fatal("a read that never started discarded a slot nothing has used", read.slot.Result)
			}
		})
	}
}

// Every condition is needed by itself: each one alone makes a result late.
func TestPageReadIsCurrentOnlyWhileNothingItStartedWithChanged(t *testing.T) {
	a, _, _ := blameFixture(t)
	s := a.current()
	p := newPage(s.repo, "tag", "tag")
	s.pages.Append(p)
	slot := &p.primaryJob
	read := a.newPageRead(s, p, slot, nil)
	read.resources = a.repositoryTaskResources(nil, slot, p.repo)
	slot.Seq, read.generation = 3, 3
	a.taskBinding = read.resources.binding
	if !read.current(a) {
		t.Fatal("a read that nothing changed is late")
	}
	id := p.ID()
	for name, change := range map[string][2]func(){
		"quitting":        {func() { a.closing = true }, func() { a.closing = false }},
		"newer read":      {func() { slot.Seq = 4 }, func() { slot.Seq = 3 }},
		"never admitted":  {func() { slot.Seq, read.generation = 0, 0 }, func() { slot.Seq, read.generation = 3, 3 }},
		"page replaced":   {func() { p.installPageState(p.WithID("other")) }, func() { p.installPageState(p.WithID(id)) }},
		"other execution": {func() { a.commands.active = &cmdexec.Execution{} }, func() { a.commands.active = nil }},
		"other task":      {func() { a.commands.activeTask = &cmdexec.Task{} }, func() { a.commands.activeTask = nil }},
		"task alone":      {func() { read.task = &cmdexec.Task{}; a.commands.activeTask = read.task }, func() { read.task, a.commands.activeTask = nil, nil }},
		"other binding":   {func() { a.taskBinding = nil }, func() { a.taskBinding = read.resources.binding }},
	} {
		change[0]()
		if read.current(a) {
			t.Error("still current:", name)
		}
		change[1]()
		if !read.current(a) {
			t.Fatal("not restored:", name)
		}
	}
	a.taskBinding = nil
}

// Each read compares its own target, so a late result cannot fill a page that
// has since moved on. Every comparison is needed by itself.
func TestEveryPageReadComparesItsTarget(t *testing.T) {
	a, _, _ := blameFixture(t)
	s := a.current()
	other := *s.repo
	other.Path, other.Common = t.TempDir(), "other"
	pageOf := func(kind string) *page {
		p := newPage(s.repo, kind, pagekind.Kind(kind))
		p.installPageState(p.WithRevision(s.repo.Head))
		s.pages.Append(p)
		return p
	}
	prepared := func(read *pageRead, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		read.resources = a.repositoryTaskResources(nil, read.slot, read.repo)
		read.slot.Seq, read.generation = 3, 3
	}
	type change struct {
		name string
		make func()
	}
	check := func(kind string, read *pageRead, current func() bool, restore func(), changes ...change) {
		t.Helper()
		a.taskBinding = read.resources.binding
		defer func() { a.taskBinding = nil }()
		repo := read.repo
		changes = append(changes, change{"repository", func() { read.repo = &other }})
		for _, c := range changes {
			if !current() {
				t.Fatal(kind, "is late before", c.name, "changes")
			}
			c.make()
			if current() {
				t.Error(kind, "still current with another", c.name)
			}
			read.repo = repo
			restore()
		}
	}

	p := pageOf("tag")
	p.nameTag("refs/tags/one")
	tag, err := a.prepareTagRead(p, nil)
	prepared(&tag.pageRead, err)
	wantTag := *tag
	check("tag", &tag.pageRead, func() bool { return a.tagReadCurrent(tag) }, func() { *tag = wantTag; p.installPageState(p.WithKind("tag")) },
		change{"object", func() { tag.target.Object = "other" }}, change{"name", func() { tag.target.Name = "other" }}, change{"kind of page", func() { p.installPageState(p.WithKind("commit")) }})

	p = pageOf("blame")
	p.installPageState(p.WithPath("README.md"))
	blame := &blameRead{pageRead: a.newPageRead(s, p, &p.primaryJob, nil), next: blame.Target{Revision: p.SourceRevision(), Path: p.CurrentPath(), Unverified: true}}
	prepared(&blame.pageRead, nil)
	wantBlame := *blame
	check("blame", &blame.pageRead, func() bool { return a.blameReadCurrent(blame) }, func() { *blame = wantBlame; p.installPageState(p.WithKind("blame")) },
		change{"revision", func() { blame.next.Revision = "other" }}, change{"path", func() { blame.next.Path = "other" }}, change{"kind of page", func() { p.installPageState(p.WithKind("commit")) }},
		change{"owner", func() { blame.next.Unverified = false }})

	p = pageOf("search")
	found := a.newSearchRead(s, p, nil, search.Target{Query: search.Query{Text: "text"}, Saved: true})
	prepared(&found.pageRead, nil)
	wantFound := *found
	p.search = p.search.WithRead(3)
	check("search", &found.pageRead, func() bool { return a.searchReadCurrent(found) }, func() { *found = wantFound; p.installPageState(p.WithKind("search")); p.search = p.search.WithRead(3) },
		change{"revision", func() { found.Revision = "other" }}, change{"kind of page", func() { p.installPageState(p.WithKind("commit")) }}, change{"list to wait for", func() { p.search = p.search.WithRead(2) }},
		change{"owner", func() { found.Next.Saved = false }})

	p = pageOf("search")
	showMatches(p, search.Query{Text: "text"}, gitread.Match{Path: "README.md", Line: 1, Text: "text"}, gitread.Match{Path: "README.md", Line: 2})
	wanted, _ := p.search.Unread(p.SourceRevision())
	hit := &nearbyRead{pageRead: a.newPageRead(s, p, &p.searchJob, nil), projection: resultProjectionToken(p), revision: p.SourceRevision(), wanted: wanted}
	prepared(&hit.pageRead, nil)
	p.search = p.search.Asking(wanted)
	wantHit, asked := *hit, p.search
	check("search context", &hit.pageRead, func() bool { return a.nearbyCurrent(hit) }, func() { *hit, p.search = wantHit, asked },
		change{"revision", func() { hit.revision = "other" }}, change{"set of results", func() { hit.projection = "other" }},
		change{"selected row", func() { selectRows(p, 1) }}, change{"requested row", func() {
			selectRows(p, 1)
			next, _ := p.search.Unread(p.SourceRevision())
			p.search = p.search.Asking(next)
			selectRows(p, 0)
		}},
		change{"path", func() { hit.wanted.Hit.Path = "other" }}, change{"line", func() { hit.wanted.Hit.Line = 9 }}, change{"text", func() { hit.wanted.Hit.Text = "other" }})

	p = pageOf("commit")
	body, err := a.prepareFileBodyRead(p, nil, "file", gitread.File{Path: "README.md"}, 1)
	prepared(&body.pageRead, err)
	wantBody := *body
	moved := *s.repo
	moved.Head = "moved"
	body.input.Comparison.New, body.input.Scope = s.repo.Head, "all"
	wantBody.input.Comparison, wantBody.input.Scope = body.input.Comparison, body.input.Scope
	check("file", &body.pageRead, func() bool { return a.fileBodyReadCurrent(body) }, func() { *body = wantBody },
		change{"document", func() { body.sourceKey = "other" }}, change{"HEAD under a working scope", func() { body.repo = &moved }},
		change{"HEAD under a working comparison", func() { body.repo, body.input.Scope, body.input.Comparison.New = &moved, "", "WORKTREE" }})
}

// A result reaches the page only inside the change its command commits.
func TestPageReadPublishesOnlyWithItsReceipt(t *testing.T) {
	a, _, _ := blameFixture(t)
	s := a.current()
	for _, refused := range []bool{false, true} {
		for _, status := range []string{"ready", "failed"} {
			t.Run(fmt.Sprint(status, " refused ", refused), func(t *testing.T) {
				p := newPage(s.repo, "tag", "tag")
				s.pages.Append(p)
				guard := a.historyOwnerGuard(s, p)
				k, err := cmdkernel.New(t.Context(), cmdkernel.Start{ExecutionID: "run", CommandID: "page.refresh", Target: cmdkernel.Target{Owner: guard.Owner}, Guard: guard})
				if err != nil {
					t.Fatal(err)
				}
				e := cmdexec.New(cmdexec.Result{RequestID: "run", CommandID: "page.refresh"}, k, &readLifecycleIntent{})
				task, err := k.BeginTask("load-tags", guard, true)
				if err != nil {
					t.Fatal(err)
				}
				read := a.newPageRead(s, p, &p.primaryJob, e)
				read.task = &cmdexec.Task{Kernel: task}
				task.Done = refused
				installed := 0
				old, next := &tag.Object{OID: "old"}, &tag.Object{OID: "next"}
				ok := read.publish(a, pageReadResult{body: bodySummary{Kind: "tag", Status: status}, before: tag.ObjectFact.Of(old), after: tag.ObjectFact.Of(next), install: func() {
					installed++
					if len(k.Result.Receipts) != 0 || !k.Applying {
						t.Error("installed outside the commit")
					}
				}})
				if refused {
					if ok || installed != 0 || len(k.Result.Receipts) != 0 || lifecycleOf(e).state.Phase != "" || k.Result.Error == nil || k.Result.Error.Code != "publication_failed" {
						t.Fatal("a refused commit left a trace", ok, installed, k.Result, lifecycleOf(e).state)
					}
					return
				}
				if !ok || (installed == 1) != (status == "ready") || len(k.Result.Receipts) != 1 {
					t.Fatal(ok, installed, k.Result)
				}
				effect := k.Result.Receipts[0].Effects[0]
				before, after := feature.LifecycleFact.In(effect.Before), feature.LifecycleFact.In(effect.After)
				if effect.Kind != "page.body."+status || before.Operation != "page.refresh" || after.Operation != "page.refresh" || after.Phase != "body-"+status || lifecycleOf(e).state != *after {
					t.Error("receipt", effect.Kind, before, after, lifecycleOf(e).state)
				}
				if tag.ObjectFact.In(effect.Before).OID != "old" || tag.ObjectFact.In(effect.After).OID != "next" {
					t.Error("receipt loses an object", effect)
				}
			})
		}
	}
}

// Rebuilding a saved page has no command to report to. A failed read leaves
// the page alone, and only the read of the whole page renews the current visit.
func TestRestoredPageReadInstallsWithoutAReceipt(t *testing.T) {
	a, _, _ := blameFixture(t)
	s := a.current()
	p := s.current()
	for _, tc := range []struct {
		status          string
		nested          bool
		installed       bool
		visitGeneration uint64
	}{{"ready", false, true, 9}, {"ready", true, true, 8}, {"failed", false, false, 8}} {
		p.primaryJob.Seq = 8
		s.navigation = trailFixture([]visit{currentVisit(p)}, 0)
		p.primaryJob.Seq = 9
		read := a.newPageRead(s, p, &p.primaryJob, nil)
		installed := false
		ok := read.publish(a, pageReadResult{body: bodySummary{Status: tc.status}, nested: tc.nested, install: func() { installed = true }})
		if ok != tc.installed || installed != tc.installed || s.navigation.At(0).HistoryGeneration != tc.visitGeneration {
			t.Error(tc, ok, installed, s.navigation.At(0).HistoryGeneration)
		}
	}
}

// own runs start while another read owns the slot.
func own(t *testing.T, read *pageRead, start func()) *pageRead {
	t.Helper()
	slot, other := read.slot, &cmdexec.Task{}
	slot.Seq, slot.Busy, slot.Result, slot.Command = 7, true, "running", other
	t.Cleanup(func() { slot.Command = nil }) // It stands for a task and cannot be stopped.
	start()
	if slot.Seq != 7 || !slot.Busy || slot.Result != "running" || slot.Command != other {
		t.Error("the slot changed hands", slot.Seq, slot.Busy, slot.Result)
	}
	return read
}

// The repository of a page can move on while Blame reads. Its receipt reports
// the repository the lines came from.
func TestBlameReceiptReportsTheRepositoryItRead(t *testing.T) {
	a, source, _ := blameFixture(t)
	q := fileSelectionQueue(a)
	p, _ := blameReadStarts["refresh"](t, a, source)
	late := finishBlameRead(t, a, q, p)
	head := p.repo.Head
	moved := *p.repo
	moved.Head = "moved"
	p.repo = &moved
	late()
	result := mustUICommandResult(t, a, a.commands.LatestID())
	for _, receipt := range result.Receipts {
		for _, effect := range receipt.Effects {
			if effect.Kind == "page.body.ready" {
				if before, after := feature.LifecycleFact.In(effect.Before), feature.LifecycleFact.In(effect.After); before.Head != head || after.Head != head {
					t.Fatal("receipt reports a repository it did not read", before.Head, after.Head)
				}
				return
			}
		}
	}
	t.Fatal("no body receipt", result.Status, result.Error)
}

// History expansion and merge statistics may borrow the accepted context,
// but must not inherit the last task or cancel a replacement before starting.
func TestPageReadFollowupRequiresItsOwnAdmission(t *testing.T) {
	a, s, p := operationFixture(t)
	e, parent := &cmdexec.Execution{}, &cmdexec.Task{}
	r := a.newPageRead(s, p, p.primaryReadSlot(), e)
	r.resources = taskResources{binding: gitread.NewBinding(a.gitExecutor())}
	r.generation, r.task, r.slot.Seq = 7, parent, 7
	a.commands.active, a.commands.activeTask, a.taskBinding = e, parent, r.resources.binding
	if !r.current(a) || r.authorized(a, false, parent) || r.start(a, parent, "", "", nil) {
		t.Fatal("completed read admitted a second time")
	}
	p.statsJob.Seq, p.statsJob.Result = 8, "running"
	for _, slot := range []*cmdexec.Slot{p.primaryReadSlot(), &p.statsJob} {
		child := r.nextPageRead(slot)
		if child.slot != slot || child.generation != 0 || child.task != nil || child.discard() || child.current(a) {
			t.Fatal("unstarted child claimed a live slot")
		}
		if child.owner != s || child.page != p || child.repo != p.repo || child.resources.binding != r.resources.binding ||
			child.execution != e || !child.guard.Matches(r.guard) || !child.authorized(a, false, parent) || child.authorized(a, true, nil) {
			t.Fatal("read lost its origin or admitted a snapshot")
		}
		if !r.current(a) || r.slot != p.primaryReadSlot() || p.statsJob.Result != "running" {
			t.Fatal("preparing another read changed its parent or a running job")
		}
		s.commandEpoch++
		if child.authorized(a, false, parent) || r.current(a) {
			t.Fatal("read retained authority after replacing the source")
		}
		s.commandEpoch--
	}

	other := newPage(s.repo, "closed", p.Kind())
	other.installPageState(other.WithID(p.ID()))
	absent := a.newPageRead(s, other, other.primaryReadSlot(), nil)
	if absent.authorized(a, true, nil) || absent.start(a, nil, "", "", nil) || absent.slot.Seq != 0 {
		t.Fatal("a same-ID page outside the window started a read")
	}
}
