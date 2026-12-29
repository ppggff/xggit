package feature

import (
	"fmt"
	"testing"
)

func TestRejectionCodePreservesWrappedRefusal(t *testing.T) {
	if RejectionCode(fmt.Errorf("outer: %w", &Rejection{Code: "invalid_arguments"})) != "invalid_arguments" || RejectionCode(fmt.Errorf("no target")) != "invalid_target" {
		t.Fatal("changed rejection code")
	}
}
