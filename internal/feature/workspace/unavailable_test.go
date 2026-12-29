package workspace

import (
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/shellview"
)

func TestOfflineRetryRequiresIdleOpenSlot(t *testing.T) {
	var v shellview.Layout
	var ready Offline[fakeSession]
	if ready.ShowUnavailable(&v, nil, false, nil) || v.Unavailable {
		t.Fatal(v)
	}
	o := Unavailable(fakeSession{path: "work"}).WithReason("missing")
	for _, busy := range []bool{true, false} {
		var frame shellview.Layout
		retry := o.ShowUnavailable(&frame, &gitread.Repo{Path: "work"}, busy, func(s string) string { return "!" + s })
		if retry == busy || !frame.Unavailable || frame.Retry.Disabled != busy || frame.Retry.Label != "!重试" || frame.Error != "missing" || frame.Path != "work" {
			t.Fatal(frame, retry)
		}
	}
}
