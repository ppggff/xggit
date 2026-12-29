package commandaudit

import (
	"go/parser"
	"go/token"
	"testing"
)

func TestReceiptObserversCannotEscapeOrChangeDeliveryOrder(t *testing.T) {
	for _, v := range []struct{ file, source string }{
		{"internal/feature/operations/observation.go", `type Observation struct{owner *session}`},
		{"internal/feature/operations/observation.go", `type Invocation struct{Publish func()}`},
		{"internal/feature/operations/observation.go", `func Track(){store.ObservePublication(x)}`},
		{"internal/feature/operations/observation.go", `func Settle(){f:=r.store.Finish;_=f}`},
		{"internal/feature/operations/destination.go", `func PublicationOwner(){store.Save()}`},
		{"internal/app/command_record.go", `func beginCommandRecord(){other.BeginObservation()}`},
		{"internal/app/command_record.go", `func retainCommandPublication(){_=operations.RetainPublication}`},
		{"internal/feature/operations/recipient.go", `func ReceiptOwner(){store.Save()}`},
		{"internal/cmdexec/receipts.go", `func Deliver(){state:=snapshot(e,r);undo(e,r);record(e,r,state);navigation(e,r);catalog(e,r);sequence()}`},
		{"internal/app/receipt_persistence.go", `func captureExecutionReceipts(){e.Kernel.OnReceipt=func(){cmdexec.Deliver(e,r,a.commandPublicationState,a.retainCommandPublication,a.consumeNavigationReceipt,a.consumeUndoReceipt,a.observeCatalogActivationSteering,nil)}}`},
		{"internal/app/restore.go", `func restore(){dispatch:=e.Kernel.OnReceipt;_=dispatch}`},
	} {
		file, err := parser.ParseFile(token.NewFileSet(), v.file, "package sample\n"+v.source, 0)
		if err != nil {
			t.Fatal(err)
		}
		var report Report
		commandObserverSource(&report, v.file, file)
		if len(report.Violations) == 0 {
			t.Fatal("unguarded", v.file)
		}
	}
}
