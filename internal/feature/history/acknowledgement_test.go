package history

import (
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/historycommand"
	"xggit/internal/historyview"
)

func TestHistoryAcknowledgementRequiresSameSourceProposalAndResult(t *testing.T) {
	var a, another Acknowledgements
	intent := historyview.Selection{Sequence: 2, Mode: "replace", Projection: "row", Target: "oid", Base: "start", Ranges: []historyview.Range{{First: "a", Last: "b", Operation: "add"}}}
	result := historycommand.SelectionResult{Sequence: 2, RequestID: "request", Accepted: true, SelectionToken: "new"}
	menu := historycommand.Result{Scope: "scope", RequestID: "request", Status: "completed"}
	if a.VerifyMenu("first", menu) || a.VerifySelection("first", intent, result) == nil || a.key != "" {
		t.Fatal("verification cannot issue an acknowledgement")
	}
	result = a.Selection("first", intent, result)
	menu = a.SignMenu("first", menu)
	if a.VerifySelection("first", intent, result) != nil || !a.VerifyMenu("first", menu) {
		t.Fatal("original acknowledgement rejected")
	}
	// A report is a read-only confirmation. Reading it again must not consume
	// the command, invoke it, or allow a different scene to claim it.
	another.SignMenu("first", menu)
	if a.VerifySelection("second", intent, result) == nil || a.VerifyMenu("second", menu) || another.VerifySelection("first", intent, result) == nil || another.VerifyMenu("first", menu) {
		t.Fatal("leaked across scenes or instances")
	}
	other := intent
	other.Target = "other"
	if a.VerifySelection("first", other, result) == nil {
		t.Fatal("wrong proposal")
	}
	result.Sequence++
	if a.VerifySelection("first", intent, result) == nil {
		t.Fatal("wrong sequence")
	}
	result.Sequence--
	result.Accepted = false
	menu.Status = "rejected"
	if a.VerifySelection("first", intent, result) == nil || a.VerifyMenu("first", menu) {
		t.Fatal("modified outcome")
	}
	args := SelectionArgs(intent)
	intent.Ranges[0].Last = "changed"
	if args.Repository != "" || args.Page != "" || args.Target != "" || len(args.Commits) != 1 || args.Commits[0] != "oid" || args.ProjectionToken != "row" || args.SelectionToken != "start" || len(args.Ranges) != 1 || args.Ranges[0].Last != "b" {
		t.Fatal(args)
	}
	intent.Mode = "toggle"
	if toggle := SelectionArgs(intent); toggle.Commits != nil || toggle.Target != "oid" {
		t.Fatal(toggle)
	}
}

func TestHistorySelectionReceiptRequiresLiveAppliedEffect(t *testing.T) {
	run := cmdexec.Result{RequestID: "r", Error: &cmdkernel.Error{Message: "late error"}, Receipts: []cmdkernel.Receipt{{Effects: []cmdkernel.Effect{{Kind: "history.selection.applied", After: cmdkernel.Target{SelectionKey: "new"}}}}}}
	live := false
	check := func(key string) historycommand.SelectionResult {
		return SelectionReceipt(3, run, func() string { return key }, func() bool { return live })
	}
	if check("new").Accepted {
		t.Fatal("detached page")
	}
	live = true
	if r := check("new"); !r.Accepted || r.RequestID != "r" || r.Sequence != 3 || r.Error != "late error" || check("old").Accepted {
		t.Fatal(r)
	}
	run.Receipts[0].Effects[0].Kind = "different"
	if check("new").Accepted {
		t.Fatal("unrelated receipt")
	}
}
