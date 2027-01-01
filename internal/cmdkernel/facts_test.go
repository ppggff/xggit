package cmdkernel

import (
	"testing"
)

func TestAsyncRequiresReadableOrTransactionalTask(t *testing.T) {
	for policy, want := range map[string]bool{"": false, "sequence-barrier": false, "read": true, "transaction": true} {
		r := ResultContract{TaskPolicies: []string{"sequence-barrier", policy}}
		if r.AllowsAsync() != want {
			t.Fatal(policy)
		}
	}
}

func TestFrozenResultOwnsTheRegisteredAuthority(t *testing.T) {
	if (ResultContract{TaskPolicies: []string{"read", "transaction"}}).AllowsTask(TaskCancellationPolicy(255)) {
		t.Fatal("an unknown cancellation policy inherited a declared task")
	}
	original := ResultContract{Effects: []string{"one.changed"}, TaskPolicies: []string{"read"}}.Bind("one", []Related{{Source: "toolbar", Effect: "usage.saved", AfterCommit: true}})
	spec := original.Freeze()
	original.Effects[0], original.TaskPolicies[0] = "two.changed", "transaction"
	visible := spec.Snapshot()
	visible.Effects[0], visible.TaskPolicies[0] = "three.changed", "transaction"
	visible.Related()[0].Effect = "other"
	execution := spec.Snapshot()
	if !spec.BoundTo("one") || !execution.Allows("one", "", "one.changed", false) || execution.Allows("one", "", "two.changed", true) || execution.Allows("one", "", "three.changed", true) || !execution.Allows("one", "toolbar", "usage.saved", true) || !execution.AllowsTask(DiscardCanceledRead) || execution.AllowsTask(SettleCanceledTransaction) {
		t.Fatal("registration borrowed mutable input or a public copy")
	}
}
