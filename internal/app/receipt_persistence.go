package app

// Cross-feature coordination. Apply each receipt to observation, undo and navigation in the
// original order.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

func (a *App) captureExecutionReceipts(e *cmdexec.Execution) {
	a.preparePanelCoordination(e)
	a.prepareNavigationProjection(e)
	a.prepareUndoProjection(e)
	e.Kernel.OnReceipt = func(r cmdkernel.Receipt) {
		cmdexec.Deliver(e, r, a.commandPublicationState, a.retainCommandPublication,
			a.consumeUndoReceipt, a.consumeNavigationReceipt, a.observeCatalogActivationSteering, func() {
				if owner := sequenceOwnerOf(e); owner != nil {
					a.captureSequenceContext(owner, r, e.Result)
				}
			})
	}
}
