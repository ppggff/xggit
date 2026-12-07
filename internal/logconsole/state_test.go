package logconsole

import "testing"

func TestConsoleReadingSelectionFiltersAndCloseAreIndependentValues(t *testing.T) {
	s := Defaults()
	s.Open = true
	s.Follow = true
	query, task := "unfinished search", "run-A/7"
	p, err := Prepare("diagnostics.filter", s, Patch{Fields: map[string]string{"query": query, "task": task}}, Record{Key: task, Task: true})
	if err != nil {
		t.Fatal(err)
	}
	query = "mutated input"
	if p.After.Query != "unfinished search" || s.Query != "" || p.After.Task != task {
		t.Fatal("candidate borrowed input or mutated applied state")
	}
	p, err = Prepare("diagnostics.select", p.After, Patch{}, Record{Key: "run-B/7", HasOutput: true})
	if err != nil || p.After.Detail.Key != "run-B/7" || p.After.Task != "run-A/7" || !p.ResetDetail {
		t.Fatal("record selection mixed cross-run task identity")
	}
	p, err = Prepare("diagnostics.filters.clear", p.After, Patch{}, Record{})
	if err != nil || p.After.Task != "" || p.After.Query != "" || !p.After.Detail.Open || p.After.Detail.Key != "run-B/7" || !p.After.Follow {
		t.Fatal("clearing conditions reset independent reading")
	}
	before := p.After
	p, err = Prepare("diagnostics.close", before, Patch{}, Record{})
	if err != nil || p.After.Open || p.After.Detail.Open || p.After.Epoch != before.Epoch+1 || p.After.Detail.Key != before.Detail.Key || p.After.Follow != before.Follow {
		t.Fatal("close lost reading or live identity")
	}
}

func TestConsolePreparationRejectsMissingContractsAndCrossRunTask(t *testing.T) {
	s := Defaults()
	s.Open = true
	bad, task := "unsupported", "run-A/3"
	for _, tc := range []struct {
		id string
		p  Patch
		r  Record
	}{
		{"diagnostics.unimplemented", Patch{}, Record{}},
		{"diagnostics.filter", Patch{Fields: map[string]string{"source": bad}}, Record{}},
		{"diagnostics.filter", Patch{Fields: map[string]string{"task": task}}, Record{Key: "run-B/3", Task: true}},
		{"diagnostics.select", Patch{}, Record{}},
		{"diagnostics.task", Patch{}, Record{Key: task}},
		{"diagnostics.wrap", Patch{}, Record{}},
		{"diagnostics.follow", Patch{}, Record{}},
	} {
		if _, err := Prepare(tc.id, s, tc.p, tc.r); err == nil {
			t.Fatal("missing or mismatched contract accepted", tc.id)
		}
	}
}

func TestConsoleOpenKeepsReadingAndBindsExplicitOperationContext(t *testing.T) {
	s := Defaults()
	s.Query = "retain ordinary query"
	s.Action = "old action"
	s.Task = "old-run/1"
	s.Detail = Detail{Open: true, Key: "fixed-run/8", Loaded: true, Section: "stderr", Wrap: true}
	v, err := Open(s, OpenContext{})
	if err != nil || !v.After.Open || v.After.Query != s.Query || v.After.Detail != s.Detail || v.After.Action != "" || v.After.Task != "" || v.After.FromOperations || v.After.Epoch != s.Epoch+1 {
		t.Fatal("ordinary opening replaced reading or retained old scope", err)
	}
	v, err = Open(s, OpenContext{FromOperations: true, Operation: "owned-operation", Task: "owned-run/2"})
	closedDetail := s.Detail
	closedDetail.Open = false
	if err != nil || v.After.Query != "" || v.After.Source != "all" || v.After.Action != "owned-operation" || v.After.Task != "owned-run/2" || !v.After.FromOperations || v.After.Detail != closedDetail {
		t.Fatal("operation opening mixed old conditions or reading", err)
	}
	if _, err = Open(s, OpenContext{Task: "unowned-run/1"}); err == nil {
		t.Fatal("unowned operation context accepted")
	}
}
