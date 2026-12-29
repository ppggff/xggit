package search

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/pagekind"

	"xggit/internal/gitread"
	"xggit/internal/searchread"
	"xggit/internal/viewstate"
)

// Nearby asks for the file around the match under the cursor.
type Nearby struct {
	Hit   gitread.Match
	row   int
	lines []string // when the page has them already
}

// Known reports a file that does not have to be read.
func (v Nearby) Known() bool { return v.lines != nil }

// Read reads the file. It fails when the file is no longer what was searched.
func (v Nearby) Read(ctx context.Context, repo *gitread.Repo, revision string) ([]string, error) {
	data, err := repo.Blob(ctx, revision, v.Hit.Path, gitread.MaxBlob)
	if err != nil {
		return nil, err
	}
	return searchread.ContextLines(data, v.Hit)
}

// Unread is the file that the page wants and has not asked for yet.
func (s State) Unread(revision string) (Nearby, bool) { return s.unreadAt(revision, s.row) }

func (s State) unreadAt(revision string, row int) (Nearby, bool) {
	hit, ok := s.at(row)
	if !ok || row == s.asked {
		return Nearby{}, false
	}
	v := Nearby{Hit: detachedMatch(hit), row: row}
	// A file in the worktree may have changed since.
	if revision != "WORKTREE" && s.file.id != 0 && s.file.hit.Path == hit.Path && searchread.Validate(s.file.lines, hit) == nil {
		v.lines = s.file.lines
	}
	return v, true
}

// Asking leaves the file that is shown in place until the other has been read.
func (s State) Asking(v Nearby) State {
	s.asked = v.row
	x, y := float32(0), float32(0)
	if s.held {
		x, y = s.file.x, s.file.y
	}
	s.held = false
	if v.Known() {
		s.previous = excerpt{}
		return s.showing(v, v.lines, x, y)
	}
	if s.file.id != 0 {
		s.previous = s.file
	}
	s.file = excerpt{x: x, y: y}
	return s
}

// Asks reports whether the page still wants that file.
func (s State) Asks(v Nearby) bool {
	hit, ok := s.at(s.row)
	return ok && s.row == v.row && s.asked == v.row && targetOf(hit) == targetOf(v.Hit) && hit.Text == v.Hit.Text
}

func (s State) WithNearby(v Nearby, lines []string) State {
	s.previous = excerpt{}
	return s.showing(v, slices.Clone(lines), s.file.x, s.file.y)
}

func (s State) showing(v Nearby, lines []string, x, y float32) State {
	s.excerpts++
	s.file = excerpt{id: s.excerpts, hit: detachedMatch(v.Hit), lines: lines, found: s.results.index[v.Hit.Path], x: x, y: y}
	return s
}

// File is the path of the file that has been read for the page and how many
// lines it has.
func (s State) File() (path string, lines int) { return s.file.hit.Path, len(s.file.lines) }

// Ready reports that the file belongs to the match under the cursor, unlike one
// that is only left in place.
func (s State) Ready() bool { return s.file.id != 0 && s.asked == s.row }

func (s State) displayed() excerpt {
	if s.file.id != 0 {
		return s.file
	}
	return s.previous
}

// Displayed is the match whose surroundings can be seen.
func (s State) Displayed() (gitread.Match, bool) {
	v := s.displayed()
	return detachedMatch(v.hit), v.id != 0
}

// WithScroll records how far the file with that name has been scrolled.
func (s State) WithScroll(name string, x, y float32) State {
	if s.file.id != 0 && name == s.file.name() && viewstate.ValidCoordinate(float64(x)) && viewstate.ValidCoordinate(float64(y)) {
		s.file.x, s.file.y = x, y
	}
	return s
}

func (e excerpt) name() string {
	if e.id == 0 {
		return ""
	}
	return strconv.FormatUint(e.id, 10)
}

// NeedsContext is a cheap admission check. PrepareNearby freezes the hit
// and validates any cached lines once, after the original page is known.
func (s State) NeedsContext() bool { _, ok := s.at(s.row); return ok && s.asked != s.row }

func PrepareNearby(bound bool, read func() (State, pagekind.Kind, string)) (Nearby, bool, error) {
	if !bound {
		return Nearby{}, false, errors.New("搜索上下文缺少原页面")
	}
	state, kind, revision := read()
	if kind != pagekind.Search {
		return Nearby{}, false, errors.New("搜索上下文缺少原页面")
	}
	v, ok := state.Unread(revision)
	return v, ok, nil
}

func (wanted Nearby) Targets(revision string, current State, from feature.LifecycleSummary) (cmdkernel.Target, cmdkernel.Target) {
	hit := wanted.Hit
	path, lines := current.File()
	before := feature.BodySummary{Kind: "search-context", Revision: revision, Path: path, Count: lines}
	after := feature.BodySummary{Kind: "search-context", Revision: revision, Path: hit.Path, Status: "pending"}
	if wanted.Known() {
		after.Status, after.Count = "ready", lines
	}

	to := from
	from.Path = path
	to.Phase, to.Path = "context-requested", hit.Path
	target := func(body *feature.BodySummary, page *feature.LifecycleSummary) cmdkernel.Target {
		return cmdkernel.Target{Facts: cmdkernel.Facts{feature.BodyFact.Of(body), feature.LifecycleFact.Of(page)}}
	}
	return target(&before, &from), target(&after, &to)
}
