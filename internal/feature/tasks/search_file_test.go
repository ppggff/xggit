package tasks

import (
	"testing"
	"xggit/internal/pagekind"
)

func TestCancelSearchFileOnlyForRunningSearchPage(t *testing.T) {
	if !CancelSearchFile(pagekind.Search, true) || CancelSearchFile(pagekind.Search, false) || CancelSearchFile(pagekind.File, true) || CancelSearchFile(pagekind.History, true) {
		t.Fatal("wrong cancellation scope")
	}
}
