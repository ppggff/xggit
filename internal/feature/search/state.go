package search

import (
	"slices"

	"xggit/internal/gitread"
	"xggit/internal/rowset"
	"xggit/internal/searchread"
	"xggit/internal/searchview"
	"xggit/internal/stdwidgets"
	"xggit/internal/viewstate"
)

// Target is a search that is run, and where its page is then read. Without a
// Place the page starts at the first match. Saved marks a page that is being
// restored: it takes its scroll position from the Place too.
type Target struct {
	Query Query
	Place *Saved
	Saved bool
}

// State is the results that a page shows, the matches selected among them, and
// the file around the match under the cursor. The methods that change something
// return a changed copy.
type State struct {
	subset  []searchread.Target // the lines a page of chosen results is limited to
	results Results
	shown   bool
	row     int             // under the cursor
	chosen  rowset.Set[int] // replaced as a whole, because copies share its keys

	next *Target // the saved search that has yet to be run again
	read uint64  // whose results may be shown, until something else is wanted

	position stdwidgets.ListPosition
	version  uint64
	delivery searchview.Delivery

	asked    int     // the row whose file is wanted
	file     excerpt // of that row, once it has been read
	previous excerpt // shown until then
	excerpts uint64  // how many there have been
	held     bool    // the file that is asked for next keeps its scroll position
}

// excerpt is the file around a match, and how far it has been scrolled.
type excerpt struct {
	id    uint64 // 0 shows nothing
	hit   gitread.Match
	lines []string
	found map[int]gitread.Match // the other matches of the file, by line
	x, y  float32
}

func New() State { return State{row: -1, asked: -1} }

// Within limits the page to some lines of what it finds.
func (s State) Within(subset []searchread.Target) State {
	s.subset = slices.Clone(subset)
	return s
}

// Subset returns those lines, which callers must not change.
func (s State) Subset() []searchread.Target { return s.subset }

// Awaiting waits for a saved search to be run again.
func (s State) Awaiting(next Target) State {
	next.Saved = true
	s.next, s.read = &next, 0
	return s
}

// NotWaiting gives up a saved search, because the page is being restored anew.
func (s State) NotWaiting() State {
	s.next, s.read = nil, 0
	return s
}

// WithRead follows the read of a search. What is shown stays until there is a
// result, and a saved search is kept when there is none.
func (s State) WithRead(read uint64) State {
	s.read = read
	return s
}

func (s State) Owns(read uint64) bool { return read != 0 && s.read == read }

// Waiting returns the saved search that has yet to be run again.
func (s State) Waiting() (Target, bool) {
	if s.next == nil {
		return Target{}, false
	}
	return *s.next, true
}

// Again is the search that is shown, to be read once more at the same place.
func (s State) Again() Target {
	place := s.Save()
	return Target{Query: s.results.query, Place: &place}
}

// WithResults shows what a search has found.
func (s State) WithResults(target Target, results Results) State {
	last, x, y := s.displayed(), s.file.x, s.file.y
	s.next, s.read = nil, 0
	s.results, s.shown = results, true
	s.asked, s.file, s.previous, s.held = -1, excerpt{}, excerpt{}, false

	rows := s.place(target.Place)
	s.chosen.Replace(rows)
	if s.row >= 0 && !target.Saved {
		s.previous = last
	}
	position := s.position
	if place := target.Place; place != nil {
		if hit, ok := s.Selected(); ok && place.MatchTarget != nil {
			s.held = targetOf(hit) == *place.MatchTarget
		}
		s.file.x, s.file.y = x, y // may have been scrolled since the search began
		if target.Saved {
			s.file.x, s.file.y = place.SearchX, place.SearchY
			position = place.Matches
			if place.MatchesAnchor != nil {
				if at := results.rowsOf([]searchread.Target{*place.MatchesAnchor}); len(at) > 0 {
					position.Row = at[0]
				}
			}
		}
	}
	return s.MovedTo(position)
}

// place puts the cursor where it was and returns the rows that were selected.
func (s *State) place(place *Saved) []int {
	last := len(s.results.hits) - 1
	if last < 0 {
		s.row = -1
		return nil
	}
	s.row = 0
	if place == nil {
		return []int{0}
	}
	if place.MatchTarget == nil {
		s.row = max(0, min(place.MatchRow, last))
	} else if at := s.results.rowsOf([]searchread.Target{*place.MatchTarget}); len(at) > 0 {
		s.row = at[0]
	}
	if place.MatchSelectedTargets != nil {
		return s.results.rowsOf(place.MatchSelectedTargets)
	}
	var rows []int
	for _, i := range place.MatchSelected {
		if i >= 0 && i <= last && !slices.Contains(rows, i) {
			rows = append(rows, i)
		}
	}
	return rows
}

func (s State) Shown() bool { return s.shown }

// Query is the search whose results are shown.
func (s State) Query() Query { return s.results.query }

// Matches returns the lines that are shown, which callers must not change.
func (s State) Matches() []gitread.Match { return s.results.hits }

func (s State) Files() int { return len(s.results.index) }

// Row is the index of the match under the cursor, or one that no match has.
func (s State) Row() int { return s.row }

func (s State) Selected() (gitread.Match, bool) { return s.at(s.row) }

func (s State) at(row int) (gitread.Match, bool) {
	if row >= 0 && row < len(s.results.hits) {
		return s.results.hits[row], true
	}
	return gitread.Match{}, false
}

func (s State) Marked() rowset.Set[int] { return s.chosen }

// MarkedMatches returns the selected matches in the order of the list.
func (s State) MarkedMatches() []gitread.Match {
	var out []gitread.Match
	for _, row := range s.chosen.Sorted() {
		out = append(out, s.results.hits[row])
	}
	return out
}

// WithSelection puts the cursor on a row and selects others, or the same one.
func (s State) WithSelection(row int, rows []int) State {
	s.row = row
	s.chosen.Replace(rows)
	return s
}

func (s State) Position() stdwidgets.ListPosition { return s.position }

// WithPosition records where the list has been scrolled to.
func (s State) WithPosition(position stdwidgets.ListPosition) State {
	s.position = position
	return s
}

// MovedTo asks the list to take a position.
func (s State) MovedTo(position stdwidgets.ListPosition) State {
	position.Row = max(0, position.Row)
	if !viewstate.ValidCoordinate(position.Offset) {
		position.Offset = 0
	}
	s.position = position
	s.version++
	s.delivery = searchview.Delivery{}
	return s
}

// RevealedTo asks the list to scroll just far enough to show a row.
func (s State) RevealedTo(row int) State {
	s.version++
	s.delivery = searchview.Delivery{Version: s.version, Row: row}
	return s
}

// Version counts what the list has been asked for. A position it reports for an
// earlier count is out of date.
func (s State) Version() uint64 { return s.version }

// Delivery is the row that the list has yet to scroll to.
func (s State) Delivery() searchview.Delivery { return s.delivery }

func (s State) WithDelivered(version uint64) State {
	if s.delivery.Version == version {
		s.delivery = searchview.Delivery{}
	}
	return s
}

// Document is what is shown, under the names of the page.
func (s State) Document(values searchview.DocumentValues) searchview.Document {
	values.Query, values.Regexp, values.Subset = s.results.query.Text, s.results.query.Regexp, len(s.subset) > 0
	return s.results.document.WithValues(values)
}

// Title names a page that has searched.
func (s State) Title() string {
	switch text := s.results.query.Text; {
	case text == "":
		return "搜索"
	case len(s.subset) > 0:
		return "结果选集 · " + text
	default:
		return "搜索 · " + text
	}
}
