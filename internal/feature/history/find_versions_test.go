package history

import (
	"testing"
	"xggit/internal/historyread"
)

func TestFindVersionsKeepIntentSeparateFromPublication(t *testing.T) {
	var v FindVersions
	check := func(intent, revision uint64) {
		t.Helper()
		if v.Intent() != intent || v.Revision() != revision {
			t.Fatal(v, intent, revision)
		}
	}
	check(0, 0)
	v.Requested(false)
	check(1, 0)
	v.Requested(true)
	check(2, 1)
	v.Published()
	check(2, 2)
	v.Converted(InputRoute{})
	check(2, 2)
	v.Converted(InputRoute{Convert: true})
	check(2, 3)
	var w PreparedWindow
	v.Reading(&w)
	check(3, 3)
	w.Expansion = new(historyread.PendingWindow)
	v.Reading(&w)
	check(3, 3)
}
