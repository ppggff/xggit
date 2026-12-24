package app

import (
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
)

func TestLogPreparedReaderRejectsLaterReadingAndReopenedDetail(t *testing.T) {
	a, _ := logDetailTester(t)
	args := cmdexec.Args{Scope: "diagnostic", Target: "source", Mode: "find", Query: cmdexec.Text("Alpha")}
	v, err := a.resolveReader("reader.control", args)
	if err != nil {
		t.Fatal(err)
	}
	diagnosticExecute(t, a, "find", `{"query":"other"}`)
	before := diagnosticReadingForTest(a)
	e, err := a.newReaderExecution(cmdexec.Result{RequestID: "stale-log-reader", CommandID: "reader.control"}, v)
	if err != nil {
		t.Fatal(err)
	}
	applyError := a.applyReader(e)
	e.Kernel.FinishBody(applyError)
	if applyError == nil || !reflect.DeepEqual(before, diagnosticReadingForTest(a)) || len(e.Kernel.Snapshot().Receipts) != 0 {
		t.Fatal("prepared reader overwrote a later actual reading", applyError)
	}
	b := a.bindReader(cmdexec.Args{Scope: "diagnostic", Target: "source"})
	key := diagnosticKey(a.diagnostic.detail)
	diagnosticExecute(t, a, "detail.close", `{}`)
	diagnosticExecute(t, a, "select", `{"target":"`+key+`"}`)
	diagnosticExecute(t, a, "section", `{"section":"stdout"}`)
	if r := b.send("find.open", "test", nil); r.Status != "rejected" {
		t.Fatal("old detail binding acquired reopened record", r)
	}
}
