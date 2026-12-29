package cli

import (
	"testing"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
)

func TestListenerDropsOriginalReceiptAndTemporaryAdmissions(t *testing.T) {
	var w Interaction[int]
	mark, ticket := &Admission{}, &ShowTicket{}
	releaseMark, releaseShow := w.BeginMark(mark), w.BeginShow(ticket)
	if w.MarkAdmission() != mark || w.ShowAdmission() != ticket {
		t.Fatal("missing synchronous admission")
	}
	releaseShow()
	releaseMark()
	if w.ShowAdmission() != nil || w.MarkAdmission() != nil {
		t.Fatal("admission escaped command")
	}
	w.Steer()
	req := automation.UIRequest{Operation: "once", Find: &automation.UIFindRequest{Action: "next"}}
	w.AcceptFind(true, req, true, false, 1, 2, func() int { return 3 })
	if w.Steering() != 1 || w.FindRevision() != 1 || !w.Search().Accepts(true, true, "once") {
		t.Fatal("accepted receipt missing")
	}
	w.AcceptFind(true, req, true, true, 1, 2, nil)
	if w.FindRevision() != 2 || w.Search().Accepts(true, true, "once") {
		t.Fatal("comparison retained poll authority")
	}
	w.AcceptFind(true, req, true, false, 1, 2, func() int { return 3 })
	if r := w.RecordShow(cmdexec.Result{RequestID: "old"}); r.Error != nil || !w.Operations().Contains("old") {
		t.Fatal(r)
	}
	if r := w.RecordShow(cmdexec.Result{}); r.Error == nil || !w.Operations().Contains("old") {
		t.Fatal("failed submission changed log")
	}
	w.BeginShow(ticket)
	w.BeginMark(mark)
	w.Reset()
	if w.Steering() != 0 || w.FindRevision() != 0 || w.Search().Accepts(true, true, "once") || w.MarkAdmission() != nil || w.ShowAdmission() != nil || w.Operations().Contains("old") {
		t.Fatal("new listener inherited prior authority")
	}
}
