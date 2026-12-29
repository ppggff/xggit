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

func TestRevisitSourceKeepsRenderedLine(t *testing.T) {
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
