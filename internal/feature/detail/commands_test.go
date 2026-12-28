package detail

import (
	"testing"
	"xggit/internal/cmdexec"
)

func TestHistoryMessageUsesTheAddressedPageAndCurrentRow(t *testing.T) {
	args := HistoryMessage(cmdexec.Address{Repository: "repo", Page: "page"}, 1, func(i int) string { return []string{"first", "second"}[i] })
	if args.Repository != "repo" || args.Page != "page" || args.Target != "second" {
		t.Fatal(args)
	}
}
