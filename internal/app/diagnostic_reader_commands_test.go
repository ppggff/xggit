package app

import (
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
)

func TestLogPreparedReaderRejectsLaterReadingAndReopenedDetail(t *testing.T) {
	a, _ := logDetailTester(t)
	args := termExample{Scope: "diagnostic", Target: "source", Mode: "find", Query: cmdexec.Text("Alpha")}
	req := a.pageCommandRequest("reader.control", string(cmdexec.EncodeArgs(args)))
	d, _ := findCommand(req.ID)
	v, err := formalCommandRoutes[d.handler].prepare(a, req, commandInput{Repository: args.Repository, Page: args.Page})
	if err != nil {
		t.Fatal(err)
	}
	diagnosticExecute(t, a, "find", `{"query":"other"}`)
	before := logReading(a)
	e, err := v.start(cmdexec.Result{RequestID: "stale-log-reader", CommandID: "reader.control"})
	if err != nil {
		t.Fatal(err)
	}
	applyError := v.apply(a, e)
	e.Kernel.FinishBody(applyError)
	if applyError == nil || !reflect.DeepEqual(before, logReading(a)) || len(e.Kernel.Snapshot().Receipts) != 0 {
		t.Fatal("prepared reader overwrote a later actual reading", applyError)
	}
	b := a.bindReader(readerInput{Scope: "diagnostic", Target: "source"})
	key := a.logs.Console().Detail.Key
	diagnosticExecute(t, a, "detail.close", `{}`)
	diagnosticExecute(t, a, "select", `{"target":"`+key+`"}`)
	diagnosticExecute(t, a, "section", `{"section":"stdout"}`)
	if r := b.send("find.open", "test", nil); r.Status != "rejected" {
		t.Fatal("old detail binding acquired reopened record", r)
	}
}
