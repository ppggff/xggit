package app

import (
	"strings"
	"testing"
	"xggit/internal/feature/pages"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

func TestReadingKeyOwnerScopeAndAliases(t *testing.T) {
	oid := strings.Repeat("1", 40)
	other := strings.Repeat("2", 40)
	r := &gitread.Repo{Path: "/a", Common: "/shared"}
	source := readtarget.ReadingTarget{Comparison: gitread.Comparison{New: oid}, SinglePath: "dir/a"}
	pageFor := func(repo *gitread.Repo, target readtarget.ReadingTarget) *page {
		return newReadingPage(repo, "test", pages.Load{ReadingTarget: target, Mode: 1})
	}
	p := pageFor(r, source)
	legacy := source
	legacy.Comparison.Old = oid
	q := pageFor(r, legacy)
	k := p.readingKey()
	if !q.matchesReading(k) || k != q.readingKey() || pageIdentityFor(p).Key == pageIdentityFor(q).Key {
		t.Fatal("source spelling must normalize only in memory")
	}
	for _, repo := range []*gitread.Repo{{Path: "/b", Common: r.Common}, {Path: r.Path, Common: "/another"}} {
		if pageFor(repo, source).matchesReading(k) {
			t.Fatal("matched a different repository or worktree")
		}
	}
	for _, mutate := range []func(*readtarget.ReadingTarget){
		func(v *readtarget.ReadingTarget) { v.SinglePath = "dir/b" },
		func(v *readtarget.ReadingTarget) { v.SinglePath = "" },
		func(v *readtarget.ReadingTarget) { v.Comparison.Old = other },
		func(v *readtarget.ReadingTarget) { v.Side = 1 },
		func(v *readtarget.ReadingTarget) { v.Scope = "staged" },
	} {
		value := source
		mutate(&value)
		if pageFor(r, value).matchesReading(k) {
			t.Fatalf("matched changed target %+v", value)
		}
	}
}

func TestReadingSessionInspectionBoundaries(t *testing.T) {
	a, origin, wait, req, _ := cliUIFixture(t)
	g := automation.GitRequest{Old: origin.Commit().Parents[0], New: origin.repo.Head, Path: "README.md", Side: "old"}
	q := showFile(t, a, req, wait)(g)
	target, key := q.persistentTarget(), q.readingKey()
	run := func(id string, args cmdexec.Payload) { t.Helper(); readRun(t, a, wait, id, args) }
	run("comparison.inspect", compareExample{Target: g.Old})
	saved := checkpoints.page.Decoded(checkpoints.page.Encoded(capturePage(q)))
	if q.SinglePath() != "" || q.Comparison().New != g.Old || q.displayedReading().New != g.Old {
		t.Fatal("temporary detail inherited the file restriction or wrong version")
	}
	if q.persistentTarget() != target || q.readingKey() != key || currentVisit(q).ReadingTarget != target || saved.target() != target {
		t.Fatal("navigation, workspace and reader disagree about the original target")
	}
	run("comparison.inspect", cmdexec.Empty{})
	if q.ReadingTarget() != target || q.CurrentPath() != g.Path || q.displayedReading().Version != g.Old {
		t.Fatal("return lost single-file scope or old side")
	}
}

func TestReadingFenceRejectsReactivation(t *testing.T) {
	a, p, wait, req, _ := cliUIFixture(t)
	s := a.current()
	f := a.readingFence(s, p)
	if !f.current(a, s, p) {
		t.Fatal("fresh source rejected")
	}
	showFile(t, a, req, wait)(automation.GitRequest{Old: p.repo.Head, New: p.repo.Head, Path: "README.md"})
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
	if f.current(a, s, p) {
		t.Fatal("stale source survived leave and return")
	}
}

func TestNavigationRestoresDistinctSidesInOneComparisonTab(t *testing.T) {
	a, origin, wait, req, _ := cliUIFixture(t)
	s := a.current()
	r := automation.GitRequest{Old: origin.Commit().Parents[0], New: origin.repo.Head, Path: "other.txt", Side: "new"}
	p := showFile(t, a, req, wait)(r)
	first := currentVisit(p)
	saved := capturePage(p)
	first.Saved = &saved
	target := p.ReadingTarget()
	target.Side = 1
	p.installTarget(target)
	p.detail.PendingDetail = p.detail.KeepPath(r.Path)
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	trail := navigation{}
	trail = pushVisit(trail, first)
	trail = pushVisit(trail, currentVisit(p))
	s.navigation = trail
	for _, step := range []struct{ command, side, version string }{
		{"navigation.back", "new", r.New},
		{"navigation.forward", "old", r.Old},
	} {
		readRun(t, a, wait, step.command, cmdexec.Empty{})
		displayed := p.displayedReading()
		if s.current() != p || p.SinglePath() != r.Path || displayed.Side != step.side || displayed.Version != step.version {
			t.Fatalf("%s restored %+v on page %v", step.command, displayed, s.current() == p)
		}
	}
}
