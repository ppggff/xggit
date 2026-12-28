package panels

import (
	"testing"
)

func TestManagementFiltersReadOnlyTheVisibleSection(t *testing.T) {
	v := func() string { return "visible" }
	if repo, client := ManagementFilters("drafts", v, nil); repo != "visible" || client != "" {
		t.Fatal(repo, client)
	}
	if repo, client := ManagementFilters("grants", nil, v); repo != "" || client != "visible" {
		t.Fatal(repo, client)
	}
	if repo, client := ManagementFilters("catalog", nil, nil); repo != "" || client != "" {
		t.Fatal(repo, client)
	}
}
