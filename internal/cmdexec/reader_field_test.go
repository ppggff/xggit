package cmdexec

import (
	"testing"
	"xggit/internal/cmdkernel"
)

func TestReaderFieldKeyKeepsTheSavedNamespaceAndSide(t *testing.T) {
	for _, tc := range []struct{ scope, side, region string }{
		{"page", "source", "code"}, {"page", "old", "diff"}, {"page", "new", "diff"}, {"log", "source", ""}, {"definition", "source", ""}, {"command-output", "source", ""},
	} {
		key := cmdkernel.Key(struct{ Scope, Repository, Page, Source, Side, Kind string }{tc.scope, "r", "p", "d", tc.side, "find"})
		want := "reader/" + key
		if tc.region != "" {
			want = "page/p/" + want + "/" + tc.region
		}
		if got := ReaderFieldKey(tc.scope, "r", "p", "d", tc.side, "find"); got != want || got == ReaderFieldKey(tc.scope, "r", "p", "d", tc.side, "goto") {
			t.Fatal(tc, got, want)
		}
	}
}
