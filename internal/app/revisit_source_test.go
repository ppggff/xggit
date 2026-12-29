package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"

	"github.com/egoist/mygo/ui"
)

func sourceVisitFixture(t *testing.T) (*App, *page, func(cmdexec.Result) cmdexec.Result, *ui.Tester, func(int) *page) {
	t.Helper()
	a, origin, wait, req, _ := cliUIFixture(t)
	dir := origin.repo.Path
	const path = "other.txt"
	var text strings.Builder
	for i := 1; i <= 320; i++ {
		fmt.Fprintf(&text, "row %03d of notes\n", i)
	}
	if err := os.WriteFile(filepath.Join(dir, path), []byte(text.String()), 0600); err != nil {
		t.Fatal(err)
	}
	creationGit(t, dir, "commit", "-am", "Long source")
	rev := recentTagGit(t, a, "rev-parse", "HEAD")
	s := a.current()
	readRun(t, a, wait, "file.blame", tabExample{Revision: rev, Path: path})
	previous := s.current()
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	open := showFile(t, a, req, wait)
	show := func(line int) *page {
		t.Helper()
		return open(automation.GitRequest{Old: rev, New: rev, Path: path, Start: line, End: line, Side: "new"})
	}
	return a, previous, wait, tt, show
}

func TestRevisitSourceKeepsRenderedLine(t *testing.T) {
	a, previous, wait, tt, show := sourceVisitFixture(t)
	s := a.current()
	source := show(137)
	check := func(want int) {
		t.Helper()
		for range 3 {
			tt.Frame()
		}
		rows := objectViewportRows(s.current(), "source")
		if s.current() != source || !slices.Contains(rows, want) {
			t.Fatalf("want line %d in source page %s, got %s %s visible %v", want, source.ID(), s.current().ID(), s.current().Kind(), rows)
		}
	}
	check(137)
	at := s.navigation.Index()
	first := source.fileBodyReadingValue().Code
	frozen := s.navigation.At(at).Saved
	if frozen == nil || frozen.Reading == nil || frozen.Reading.Code == nil || first.AnchorLine == 0 {
		t.Fatal("missing source visit or rendered viewport")
	}
	oldLine := frozen.Reading.Code.AnchorLine
	step := func(id string, target *page, index int) {
		t.Helper()
		readRun(t, a, wait, id, cmdexec.Empty{})
		tt.Frame()
		if s.current() != target || s.navigation.Index() != index {
			t.Fatalf("%s moved to page %s, index %d", id, s.current().ID(), s.navigation.Index())
		}
	}
	step("navigation.back", previous, at-1)
	if got := s.navigation.At(at).Saved; got == nil || got.Reading == nil || got.Reading.Code == nil || got.Inputs != nil ||
		frozen.Reading.Code.AnchorLine != oldLine || got.Reading.Code.AnchorLine != first.AnchorLine ||
		got.Reading.Code.AnchorOffset != first.AnchorOffset {
		t.Fatal("departure did not detach the rendered position from the first checkpoint")
	}
	step("navigation.forward", source, at)
	check(137)
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	check(137)

	// Two separate visits share a physical page. Replacing either stop
	// with the current page state would silently make both show line 263.
	readRun(t, a, wait, "page.activate", cmdexec.Address{Page: previous.ID()})
	tt.Frame()
	if got := show(263); got != source {
		t.Fatal("line request did not reuse the original page")
	}
	check(263)
	recent := recentPageIDs(a, s)
	order := trailPageIDs(s)
	if len(order) != at+3 {
		t.Fatalf("wrong visits %v", order)
	}
	step("navigation.back", previous, at+1)
	step("navigation.back", source, at)
	check(137)
	step("navigation.forward", previous, at+1)
	step("navigation.forward", source, at+2)
	check(263)
	// Save while on Blame, so the next command must hydrate the exact
	// saved reading without relying on the source tab's last viewport.
	step("navigation.back", previous, at+1)
	saved := captureTrail(s)
	for i, v := range saved.Visits {
		saved.Visits[i] = checkpoints.page.Decoded(checkpoints.page.Encoded(v))
	}
	restoreTrail(s, saved)
	step("navigation.back", source, at)
	check(137)
	step("navigation.forward", previous, at+1)
	step("navigation.forward", source, at+2)
	check(263)
	if !slices.Equal(recent, recentPageIDs(a, s)) || !slices.Equal(order, trailPageIDs(s)) {
		t.Fatal("stepping the trail changed its order or the recent pages")
	}
}

// One CLI handoff, several ways to leave before the editor has an actual
// viewport. A switch that needs no read remains the control case.
func TestSourceVisitBeforeFirstLayout(t *testing.T) {
	for _, path := range []string{"tab", "trail", "refresh", "saved-trail", "reused-page"} {
		t.Run(path, func(t *testing.T) {
			a, previous, wait, tt, show := sourceVisitFixture(t)
			s := a.current()
			source := show(137)
			if got := source.fileBodyReadingValue().Code; got.AnchorLine != 0 || len(got.Selections) == 0 {
				t.Fatal("fixture must have an accepted cursor before layout", got)
			}
			step := func(id string) {
				t.Helper()
				readRun(t, a, wait, id, cmdexec.Empty{})
			}
			activate := func(p *page) {
				t.Helper()
				readRun(t, a, wait, "page.activate", cmdexec.Address{Page: p.ID()})
				tt.Frame()
			}
			check := func(line int) {
				t.Helper()
				for range 4 {
					tt.Frame()
				}
				if rows := objectViewportRows(s.current(), "source"); s.current() != source || !slices.Contains(rows, line) {
					t.Fatalf("expected line %d on original page, got %v", line, rows)
				}
			}
			switch path {
			case "tab":
				activate(previous)
				activate(source)
			case "trail", "saved-trail":
				step("navigation.back")
				tt.Frame()
				if s.current() != previous {
					t.Fatal("did not return to Blame")
				}
				if path == "saved-trail" {
					saved := captureTrail(s)
					for i, v := range saved.Visits {
						saved.Visits[i] = roundTripFindPage(t, v)
					}
					restoreTrail(s, saved)
				}
				step("navigation.forward")
			case "refresh":
				step("page.refresh")
			case "reused-page":
				activate(previous)
				if show(263) != source {
					t.Fatal("second visit did not reuse the page")
				}
				check(263)
				step("navigation.back")
				tt.Frame()
				step("navigation.back")
			}
			check(137)
		})
	}
}

// Saving while the active visit is still waiting, or after layout has
// consumed it, must not turn either state into the other.
func TestReadingCheckpointTracksFirstLayout(t *testing.T) {
	a, _, _, tt, show := sourceVisitFixture(t)
	source := show(137)
	inspect := func(p *page, saved savedSession, pending string) {
		t.Helper()
		current, stop := saved.Pages[saved.Active], saved.Trail.Visits[saved.Trail.Index]
		for _, v := range []savedPage{current, stop} {
			if v.PageID != p.ID() || v.Reading == nil || v.Reading.Code == nil || v.Reading.PendingReveal != pending {
				t.Fatalf("wrong page or pending placement, want %q, got %+v", pending, v.Reading)
			}
		}
	}
	unseen := roundTripViewerSession(t, a)
	inspect(source, unseen, "source")
	for range 4 {
		tt.Frame()
	}
	if !slices.Contains(objectViewportRows(source, "source"), 137) {
		t.Fatal("target not visible")
	}
	seen := roundTripViewerSession(t, a)
	inspect(source, seen, "")
	inspect(source, unseen, "source")
	if anchor := seen.Trail.Visits[seen.Trail.Index].Reading.Code.AnchorLine; anchor == 0 || anchor != seen.Pages[seen.Active].Reading.Code.AnchorLine {
		t.Fatal("active trail still had its provisional position", anchor)
	}
	for _, saved := range []savedSession{unseen, seen} {
		b, p := reopenViewerSession(t, source.repo.Path, saved)
		if p.ID() != source.ID() || b.commands.Len() != 0 {
			t.Fatal("replayed user operation on restore")
		}
		window := ui.NewTester(b.view, 1280, 800)
		for range 4 {
			window.Frame()
		}
		if rows := objectViewportRows(p, "source"); !slices.Contains(rows, 137) || p.bodyViewport.Delivery().Kind != "" || b.commands.Len() != 0 {
			t.Fatalf("restored position %v, delivery %+v", rows, p.bodyViewport.Delivery())
		}
		inspect(p, roundTripViewerSession(t, b), "")
	}
}

// A second explicit jump on the same page supersedes even an unpainted
// request. A later manual scroll to zero must not be mistaken for that gap.
func TestNewReadingSupersedesPendingVisit(t *testing.T) {
	a, _, wait, tt, show := sourceVisitFixture(t)
	p := show(137)
	v := p.bodyViewport.Version()
	if show(263) != p || p.bodyViewport.Version() == v {
		t.Fatal("latest target not installed")
	}
	readRun(t, a, wait, "page.refresh", cmdexec.Empty{})
	for range 4 {
		tt.Frame()
	}
	if !slices.Contains(objectViewportRows(p, "source"), 263) {
		t.Fatal("newer target lost")
	}
	pos := p.fileBodyReadingValue().Code
	pos.Y, pos.AnchorLine, pos.AnchorOffset = 0, 0, 0
	restoreBodySourceFixture(p, pos)
	for range 3 {
		tt.Frame()
	}
	readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
	tt.Frame()
	readRun(t, a, wait, "navigation.forward", cmdexec.Empty{})
	for range 3 {
		tt.Frame()
	}
	if rows := objectViewportRows(p, "source"); a.current().current() != p || !slices.Contains(rows, 1) || slices.Contains(rows, 263) {
		t.Fatal("jump overrode the confirmed top of document", rows)
	}
}

// A diff needs layout geometry before it can center its side. The checkpoint
// must retain the unacknowledged caret through a remount on either side.
func TestDiffVisitAwaitingLayout(t *testing.T) {
	a, origin, wait, req, _ := cliUIFixture(t)
	a.prefs.Layout = 0
	revision := func(label string) string {
		t.Helper()
		var text strings.Builder
		for i := 1; i <= 320; i++ {
			fmt.Fprintf(&text, "%s row %03d\n", label, i)
		}
		if err := os.WriteFile(filepath.Join(origin.repo.Path, "other.txt"), []byte(text.String()), 0600); err != nil {
			t.Fatal(err)
		}
		creationGit(t, origin.repo.Path, "commit", "-am", label)
		return recentTagGit(t, a, "rev-parse", "HEAD")
	}
	old, head := revision("before"), revision("after")
	open := showFile(t, a, req, wait)
	tt := ui.NewTester(a.view, 1280, 800)
	tt.Frame()
	for _, side := range []string{"old", "new"} {
		p := open(automation.GitRequest{Old: old, New: head, Path: "other.txt", Start: 137, End: 137, Side: side})
		if r := roundTripFindPage(t, capturePage(p)).Reading; r == nil || r.PendingReveal != side {
			t.Fatalf("missing pending %s diff caret: %+v", side, r)
		}
		readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
		tt.Frame()
		readRun(t, a, wait, "navigation.forward", cmdexec.Empty{})
		for range 5 {
			tt.Frame()
		}
		if got := objectViewportRows(p, side); a.current().current() != p || !slices.Contains(got, 137) || p.bodyViewport.Delivery().Kind != "" {
			t.Fatalf("missing %s line after return: %v %+v", side, got, p.bodyViewport.Delivery())
		}
		if r := roundTripFindPage(t, capturePage(p)).Reading; r == nil || r.PendingReveal != "" {
			t.Fatal("completed diff still has a pending reveal")
		}
		readRun(t, a, wait, "page.activate", cmdexec.Address{Page: origin.ID()})
		tt.Frame()
	}
}
