package app

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/operation"
)

func (a *App) captureExecutionReceipts(e *uiCommandExecution) {
	a.preparePanelCoordination(e)
	a.prepareNavigationProjection(e)
	a.prepareUndoProjection(e)
	e.kernel.OnReceipt = func(r cmdkernel.Receipt) {
		snapshot := a.commandPublicationState(e, r)
		a.retainCommandPublication(e, r, snapshot)
		a.consumeUndoReceipt(e, r)
		a.consumeNavigationReceipt(e, r)
		a.observeCatalogActivationSteering(e, r)
		if sequenceOwnerOf(e) != nil {
			a.captureSequenceContext(sequenceOwnerOf(e), r, e.result)
		}
	}
}

type UIOperationReceipts struct {
	OperationID string                    `json:"operationId"`
	Summary     operation.ReceiptSummary  `json:"summary"`
	History     *operation.ReceiptHistory `json:"history"`
}
