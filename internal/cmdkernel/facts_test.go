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
