package history

import (
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestNextReadConsumesOnlyActionsFromTheOriginalPage(t *testing.T) {
	var next NextRead
	failed := &QueryFailure{Query: gitread.Query{Tips: []string{"base"}}, All: true}
	next.Retry(failed)
	next.Opened(pagekind.Revision)
	failed.Query.Tips[0] = "changed"
	first := next.TakeSearch()
	// A synchronous cancellation can request a later page.
	next.Advance()
	var input WindowInput
	next.TakeTarget(&input, first)
	if !input.RecordSearch || input.Advance || !input.Visit || input.Retry == nil || !input.Retry.All || input.Retry.Query.Tips[0] != "base" {
		t.Fatal(input)
	}
	next.TakeTarget(&input, next.TakeSearch())
	if input.RecordSearch || !input.Advance || input.Visit || input.Retry != nil {
		t.Fatal(input)
	}
	next.TakeTarget(&input, next.TakeSearch())
	if input.RecordSearch || input.Advance || input.Visit || input.Retry != nil {
		t.Fatal(input)
	}
	next.RecordSearch(true)
	next.Opened(pagekind.File)
	next.TakeTarget(&input, next.TakeSearch())
	if !input.RecordSearch || input.Advance || input.Visit || input.Retry != nil {
		t.Fatal(input)
	}
	next.RecordSearch(true)
	next.RecordSearch(false)
	next.TakeTarget(&input, next.TakeSearch())
	if input.RecordSearch {
		t.Fatal("a replacement filter inherited the search")
	}
}
