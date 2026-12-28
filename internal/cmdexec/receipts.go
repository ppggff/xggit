package cmdexec

import (
	"xggit/internal/cmdkernel"
)

// Deliver runs synchronously on the command's publication thread. The
// recorded snapshot must precede the undo and navigation projections.
// Sequence context is read only after the catalog has observed steering.
func Deliver(e *Execution, r cmdkernel.Receipt,
	snapshot func(*Execution, cmdkernel.Receipt) []byte,
	record func(*Execution, cmdkernel.Receipt, []byte),
	undo, navigation, catalog func(*Execution, cmdkernel.Receipt), sequence func()) {
	state := snapshot(e, r)
	record(e, r, state)
	undo(e, r)
	navigation(e, r)
	catalog(e, r)
	sequence()
}
