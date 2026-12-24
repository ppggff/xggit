package app

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
)

func (a *App) captureExecutionReceipts(e *cmdexec.Execution) {
	a.preparePanelCoordination(e)
	a.prepareNavigationProjection(e)
	a.prepareUndoProjection(e)
	e.Kernel.OnReceipt = func(r cmdkernel.Receipt) {
		snapshot := a.commandPublicationState(e, r)
		a.retainCommandPublication(e, r, snapshot)
		a.consumeUndoReceipt(e, r)
		a.consumeNavigationReceipt(e, r)
		a.observeCatalogActivationSteering(e, r)
		if sequenceOwnerOf(e) != nil {
			a.captureSequenceContext(sequenceOwnerOf(e), r, e.Result)
		}
	}
}
