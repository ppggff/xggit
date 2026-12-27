package cmdexec

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"xggit/internal/cmdkernel"
)

func TestRetainedExecutionsEvictOnlyCompletedRequests(t *testing.T) {
	var list Executions
	if list.Admission() != 0 || list.Len() != 0 || list.Count() != 0 || list.Execution("missing") != nil || list.RequestIDs() != nil {
		t.Fatal("initial list")
	}
	add := func(id string, done bool) *Execution {
		k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: id, CommandID: "read"})
		if err != nil {
			t.Fatal(err)
		}
		if done {
			k.FinishBody(nil)
		}
		e := New(Result{RequestID: id}, k, &struct{}{})
		list.Remember(e)
		return e
	}
	first := add("first", false)
	for i := range 100 {
		add(fmt.Sprint(i), false)
	}
	if list.Len() != 101 || list.Count() != 101 || list.RequestID(1) != "0" || list.Execution("first") != first || first.Admission != 1 || list.Admission() != 101 {
		t.Fatal("trimmed a running command")
	}
	list.Execution("0").Kernel.FinishBody(nil)
	list.Execution("2").Kernel.FinishBody(nil)
	last := add("last", false)
	if list.Len() != 100 || list.Count() != 100 || list.Admission() != 102 || last.Admission != 102 || list.Execution("0") != nil || list.Execution("2") != nil || list.LatestID() != "last" || !slices.Equal(list.RequestIDs()[:3], []string{"first", "1", "3"}) {
		t.Error("wrong eviction order")
	}
	first.Kernel.FinishBody(nil)
	add("new", true)
	if list.Execution("first") != nil || list.Execution("new") == nil || list.RequestID(0) != "1" || list.Len() != 100 {
		t.Error("discarded the wrong completed request")
	}
	ids := list.RequestIDs()
	ids[0] = "changed"
	seen := 0
	for id, e := range list.All() {
		if e.Result.RequestID != id || e != list.Execution(id) {
			t.Error(id)
		}
		seen++
	}
	if seen != 100 || list.RequestID(0) != "1" {
		t.Error(seen)
	}
}
