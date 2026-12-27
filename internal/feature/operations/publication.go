package operations

import (
	"encoding/json"

	"xggit/internal/cmdkernel"
	"xggit/internal/operation"
)

// CommandSource keeps user-visible origins distinct from internal actions.
func CommandSource(s string) string {
	switch s {
	case "button", "link", "menu", "shortcut", "palette", "console", "test", "composite":
		return s
	}
	return "internal"
}

// RecordStatus translates terminal outcomes. A failed command can have an
// already published prefix, including receipts of earlier sequence steps.
func RecordStatus(status string, published bool) (string, bool) {
	if status == "accepted" {
		return "", false
	}
	if status == "completed" {
		return "succeeded", true
	}
	if status == "failed" && published {
		return "partial", true
	}
	return status, true
}

// Publication copies one committed receipt, retaining the original order and
// wire representation of its typed before and after targets.
func Publication(receipt cmdkernel.Receipt) operation.Receipt {
	value := operation.Receipt{ExecutionID: receipt.ExecutionID, Sequence: receipt.Sequence, CommittedToken: operation.ReceiptToken{Run: receipt.CommittedToken.Run, Revision: receipt.CommittedToken.Revision}}
	for _, effect := range receipt.Effects {
		before, _ := json.Marshal(effect.Before)
		after, _ := json.Marshal(effect.After)
		value.Effects = append(value.Effects, operation.Effect{Kind: effect.Kind, Before: before, After: after})
	}
	return value
}
