package operations

import (
	"encoding/json"
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/operation"
)

func TestPublishedPrefixSurvivesAnUnsuccessfulCommand(t *testing.T) {
	for _, src := range []string{"button", "link", "menu", "shortcut", "palette", "console", "test", "composite"} {
		if CommandSource(src) != src {
			t.Error(src)
		}
	}
	if CommandSource("other") != "internal" || CommandSource("") != "internal" {
		t.Error("unrecognized source")
	}
	for _, tc := range []struct {
		status    string
		published bool
		want      string
	}{
		{"accepted", true, ""}, {"completed", true, "succeeded"}, {"failed", false, "failed"}, {"failed", true, "partial"}, {"canceled", true, "canceled"},
	} {
		if got, ok := RecordStatus(tc.status, tc.published); got != tc.want || ok != (tc.want != "") {
			t.Error(tc, got, ok)
		}
	}
	r := cmdkernel.Receipt{ExecutionID: "req", Sequence: 2, CommittedToken: cmdkernel.StateToken{Run: "run", Revision: 4}, Effects: []cmdkernel.Effect{{Kind: "first", Before: cmdkernel.Target{Reference: "before"}, After: cmdkernel.Target{Reference: "after"}}, {Kind: "second"}}}
	wantBefore, _ := json.Marshal(r.Effects[0].Before)
	wantAfter, _ := json.Marshal(r.Effects[0].After)
	saved := Publication(r)
	if saved.ExecutionID != "req" || saved.Sequence != 2 || saved.CommittedToken != (operation.ReceiptToken{Run: "run", Revision: 4}) || len(saved.Effects) != 2 || saved.Effects[0].Kind != "first" || saved.Effects[1].Kind != "second" || string(saved.Effects[0].Before) != string(wantBefore) || string(saved.Effects[0].After) != string(wantAfter) {
		t.Error(saved)
	}
	if Publication(cmdkernel.Receipt{}).Effects != nil {
		t.Error("invented empty effects")
	}
}
