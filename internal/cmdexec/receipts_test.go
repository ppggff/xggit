package cmdexec

import (
	"testing"
	"xggit/internal/cmdkernel"
)

func TestDeliveryRetainsSnapshotBeforeApplyingProjections(t *testing.T) {
	e := new(Execution)
	r := cmdkernel.Receipt{ExecutionID: "same", Sequence: 2}
	var order string
	step := func(label string) func(*Execution, cmdkernel.Receipt) {
		return func(owner *Execution, event cmdkernel.Receipt) {
			if owner != e || event.ExecutionID != r.ExecutionID || event.Sequence != r.Sequence {
				t.Fatal(label, owner, event)
			}
			order += label
		}
	}
	Deliver(e, r, func(owner *Execution, event cmdkernel.Receipt) []byte {
		step("S")(owner, event)
		return []byte(order)
	},
		func(owner *Execution, event cmdkernel.Receipt, state []byte) {
			if string(state) != "S" {
				t.Fatal(state)
			}
			step("R")(owner, event)
		}, step("U"), step("N"), step("C"), func() { order += "Q" })
	if order != "SRUNCQ" {
		t.Fatal(order)
	}
}
