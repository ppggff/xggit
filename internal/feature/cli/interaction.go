package cli

import (
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
)

// Interaction belongs to one enabled CLI listener on the owner thread.
// Stopping that listener discards its tickets, operation IDs and search
// receipts together. None are workspace data.
type Interaction[F comparable] struct {
	steering, findRevision uint64
	search                 SearchReceipt[F]
	mark                   *Admission
	show                   *ShowTicket
	operations             ShowLog
}

func (w *Interaction[F]) Reset()                   { *w = Interaction[F]{} }
func (w *Interaction[F]) Steer()                   { w.steering++ }
func (w *Interaction[F]) Steering() uint64         { return w.steering }
func (w *Interaction[F]) FindRevision() uint64     { return w.findRevision }
func (w *Interaction[F]) Search() SearchReceipt[F] { return w.search }

// AcceptFind only follows an accepted command. Even a comparison search
// advances the version, but it cannot leave a pollable history receipt.
func (w *Interaction[F]) AcceptFind(local bool, r automation.UIRequest, history, comparison bool, page, intent uint64, focus func() F) {
	w.findRevision++
	w.search = AcceptedSearch(local, r, history, comparison, page, intent, focus)
}

// Temporary admissions exist only during the matching synchronous command.
func (w *Interaction[F]) BeginMark(mark *Admission) func() {
	w.mark = mark
	return func() { w.mark = nil }
}
func (w *Interaction[F]) MarkAdmission() *Admission { return w.mark }
func (w *Interaction[F]) BeginShow(show *ShowTicket) func() {
	w.show = show
	return func() { w.show = nil }
}
func (w *Interaction[F]) ShowAdmission() *ShowTicket { return w.show }
func (w *Interaction[F]) RecordShow(result cmdexec.Result) automation.Response {
	next, failure := w.operations.Record(result)
	if failure.Error == nil {
		w.operations = next
	}
	return failure
}
func (w *Interaction[F]) Operations() ShowLog { return w.operations }
