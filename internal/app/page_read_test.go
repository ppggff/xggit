package app

import (
	"testing"

	"xggit/internal/blamestate"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/readwait"
)

// A finished execution cannot start a read. The read another execution runs in
// the same slot, and what the page waits for, stay as they are.
func TestRefusedPageReadLeavesTheSlotToItsOwner(t *testing.T) {
	a, _, _ := blameFixture(t)
	s := a.current()
	closed := a.commands.executions[a.commands.order[len(a.commands.order)-1]]
	if closed.Kernel.Running() {
		t.Fatal("fixture execution still runs")
	}
	pageOf := func(kind string) *page {
		p := newPage(s.repo, kind, kind)
		p.sourceRev = s.repo.Head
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
			plan, err := a.prepareSearchRead(pageOf("search"), closed)
			if err != nil {
				t.Fatal(err)
			}
			plan.resources = resources(plan.slot, plan.page)
			return own(t, &plan.pageRead, func() { a.beginSearchRead(plan, nil) })
		},
		"search context": func() *pageRead {
			p := pageOf("search")
			p.matches, p.matchRow = []gitread.Match{{Path: "README.md", Line: 1}}, 0
			p.searchReading.row = -1
			plan, err := a.prepareSearchContext(p, closed)
			if err != nil || plan == nil {
				t.Fatal(err, plan)
			}
			plan.resources = resources(plan.slot, p)
			return own(t, &plan.pageRead, func() { a.beginSearchContextRead(plan, nil) })
		},
		"file": func() *pageRead {
			plan, err := a.prepareFileBodyRead(pageOf("commit"), "file", gitread.File{Path: "README.md"}, 1)
			if err != nil {
				t.Fatal(err)
			}
			plan.execution, plan.resources = closed, resources(plan.slot, plan.page)
			return own(t, &plan.pageRead, func() { a.beginFileBodyRead(plan, nil) })
		},
		"blame": func() *pageRead {
			p := pageOf("blame")
			p.currentPath = "README.md"
			read := a.newPageRead(s, p, &p.primaryJob, closed)
			return own(t, &read, func() {
				a.beginBlameRead(closed, nil, s, p, blamestate.Target{Location: p.repo.Location(), Revision: p.sourceRev, Path: p.currentPath}, resources(&p.primaryJob, p))
			})
		},
	} {
		t.Run(name, func(t *testing.T) {
			read := start()
			p := read.page
			if read.generation != 0 || read.task != nil || read.current(a) {
				t.Fatal("refused read took over the running one", read.generation)
			}
			if p.blame.Phase() != readwait.Idle || p.primary.phase() != readwait.Idle {
				t.Fatal("page waits for a read that never started")
			}
			if read.discard() || read.slot.Result != "running" {
				t.Fatal("refused read discarded the running one", read.slot.Result)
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
	id := p.id
	for name, change := range map[string][2]func(){
		"quitting":        {func() { a.closing = true }, func() { a.closing = false }},
		"newer read":      {func() { slot.Seq = 4 }, func() { slot.Seq = 3 }},
		"never admitted":  {func() { slot.Seq, read.generation = 0, 0 }, func() { slot.Seq, read.generation = 3, 3 }},
		"page replaced":   {func() { p.id = "other" }, func() { p.id = id }},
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
	late := finishBlameRead(t, q, p)
	head := p.repo.Head
	moved := *p.repo
	moved.Head = "moved"
	p.repo = &moved
	late()
	result := mustUICommandResult(t, a, a.commands.order[len(a.commands.order)-1])
	for _, receipt := range result.Receipts {
		for _, effect := range receipt.Effects {
			if effect.Kind == "page.body.ready" {
				if before, after := lifecycleFact.In(effect.Before), lifecycleFact.In(effect.After); before.Head != head || after.Head != head {
					t.Fatal("receipt reports a repository it did not read", before.Head, after.Head)
				}
				return
			}
		}
	}
	t.Fatal("no body receipt", result.Status, result.Error)
}
