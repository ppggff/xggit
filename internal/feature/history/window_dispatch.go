package history

import (
	"xggit/internal/historyread"
)

// A restored window never records a new history entry, visits another
// destination or contributes an undo record.
func (w PreparedWindow) Passive() PreparedWindow {
	w.Record, w.RecordPage, w.RecordUndo, w.Advance = false, false, false, false
	return w
}

// Expansion continues the already published request. Preserve its
// traversal and pending search direction, without producing a second record.
func (w PreparedWindow) Expanded(next *historyread.PendingWindow, shared, remote bool, selected string, revision uint64) PreparedWindow {
	w.More, w.Continuing, w.ReplaceWindow = true, true, true
	w.Record, w.RecordPage, w.RecordUndo = false, false, false
	w.Request = ExpansionRequest(w.Request, shared, remote)
	w.Expansion, w.SelectedID, w.ExpansionSelection = next, selected, revision
	return w
}
func (w PreparedWindow) SourceCheck() SourceCheck {
	return SourceCheck{Request: w.Request, Requested: w.Requested, More: w.More, Expanding: w.Expansion != nil, ObservedTips: w.ObservedTips}
}
func (w PreparedWindow) Update(external, saved bool) WindowUpdate {
	return WindowUpdate{More: w.More, Replace: w.ReplaceWindow, External: external, Expansion: w.Expansion != nil, Advance: w.Advance, Continuing: w.Continuing, Live: w.Live, Saved: saved, Record: w.Record}
}
func (w PreparedWindow) Followup(recent, files bool) Continuation {
	return AfterRead(w.Record, w.More, w.RecordPage, w.Advance, recent, files)
}
func (w PreparedWindow) Dispatch(saved, snapshot, ready, external, dirty bool) Dispatch {
	return Dispatch{More: w.More, Replacing: w.ReplaceWindow, Saved: saved, Snapshot: snapshot, Ready: ready, External: external, Dirty: dirty, Advance: w.Advance}
}

// ContinueWindow refuses expansion if a stale or failed delivery did
// not install the preceding window, even when the worker returned a prefix.
func ContinueWindow(next *historyread.PendingWindow, published, installed bool, err error) bool {
	return next != nil && published && installed && err == nil
}
