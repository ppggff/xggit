package commandaudit

import (
	"testing"
)

func TestComparisonControlsUseOnlyDetachedPosition(t *testing.T) {
	const lib = "xggit/internal/stdwidgets"
	if got := adapterMembers("internal/feature/compare/controls.go", lib); got != "ListPosition" {
		t.Fatal(got)
	}
	if permittedAdapterPackage("internal/feature/compare/other.go", lib) || permittedAdapterPackage("internal/feature/compare/controls.go", "xggit/internal/stdreader") {
		t.Fatal("comparison UI scope widened")
	}
}
