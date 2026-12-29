package history

import (
	"xggit/internal/pagekind"
)

// NextRead belongs to one live page. These requests are never saved.
// They are consumed on admission, even if the later read is canceled.
type NextRead struct {
	record, advance, visit bool
	retry                  *QueryFailure
}

func (n *NextRead) RecordSearch(record bool)  { n.record = record }
func (n *NextRead) Advance()                  { n.advance = true }
func (n *NextRead) Opened(kind pagekind.Kind) { n.visit = kind == pagekind.Revision }
func (n *NextRead) Retry(failure *QueryFailure) {
	n.record = true
	n.retry = cloneFailure(failure)
}

// Stopping a location task may synchronously publish its completion.
// Freeze the search actions before the stop and take the target after it,
// so a newly requested step survives for the following read.
type searchActions struct{ record, advance bool }

func (n *NextRead) TakeSearch() searchActions {
	a := searchActions{record: n.record, advance: n.advance}
	n.record, n.advance = false, false
	return a
}
func (n *NextRead) TakeTarget(input *WindowInput, search searchActions) {
	input.RecordSearch, input.Advance = search.record, search.advance
	input.Visit, input.Retry = n.visit, n.retry
	n.visit, n.retry = false, nil
}
