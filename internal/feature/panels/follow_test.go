package panels

import (
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

func TestDismissalNeedsTheAdmittedWindowAndCommittedTrigger(t *testing.T) {
	v := Windows{Navigator: true, Activity: true, Settings: true, Query: "q", Category: "files", NavigatorRevision: 3, SettingsSession: 6, ActivitySession: 9}
	f := Admit(v, false)
	if f.DismissNavigator("theme.imported", v) || f.DismissSettings(false, v) || f.DismissActivity(false, "ui.state", "page.activated", v, nil) {
		t.Fatal("unexpected dismissal")
	}
	stale := v
	stale.Query = "different"
	stale.SettingsSession++
	stale.ActivitySession++
	f = Admit(v, true)
	if f.DismissNavigator("file.exported", stale) || f.DismissNavigator("file.exported", v) || f.DismissSettings(true, stale) || f.DismissSettings(true, v) || f.DismissActivity(true, "ui.state", "", stale, nil) || f.DismissActivity(true, "ui.state", "", v, nil) {
		t.Fatal("consumed intent followed a replacement")
	}
	f = Admit(v, true)
	if f.DismissNavigator("page.activated", v) || !f.DismissNavigator("theme.imported", v) || f.DismissNavigator("file.exported", v) {
		t.Fatal("navigator claimed twice")
	}
	if f.DismissActivity(false, "page.activate", "pending", v, nil) || f.DismissActivity(false, "history.locate", "page.body.ready", v, func() bool { return false }) || !f.DismissActivity(false, "history.locate", "page.body.ready", v, func() bool { return true }) || f.DismissActivity(true, "", "", v, nil) {
		t.Fatal("navigation did not settle exactly once")
	}
	shown := cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: "updates", Visible: true})}}
	utility := OpenedUtility("app.updates", shown, false)
	if !utility || !f.DismissSettings(utility, v) || f.DismissSettings(utility, v) || OpenedUtility("app.updates", cmdkernel.Target{}, true) || !OpenedUtility("diagnostics.open", cmdkernel.Target{}, true) {
		t.Fatal("utility dismissal")
	}
	f = Admit(v, true)
	receipts := []cmdkernel.Receipt{{Effects: []cmdkernel.Effect{{Kind: "source"}}}}
	first, ok := f.Next(receipts)
	receipts = append(receipts, cmdkernel.Receipt{Effects: []cmdkernel.Effect{{Kind: "nested"}}})
	nested, more := f.Next(receipts)
	if _, again := f.Next(receipts); !ok || !more || again || first[0].Kind != "source" || nested[0].Kind != "nested" {
		t.Fatal("receipt consumed out of order")
	}
}

func TestReplayOnlyDismissesAnUneditedSearch(t *testing.T) {
	if FollowReplay("search.run") || !FollowReplay("search.replay") {
		t.Fatal("replay admission")
	}
	r := BindReplay(cmdkernel.Guard{SourceEpoch: 99}, 7, "text")
	if _, ok := r.Match(false, 7, "text"); ok {
		t.Fatal("closed")
	}
	if _, ok := r.Match(true, 8, "text"); ok {
		t.Fatal("changed")
	}
	if _, ok := r.Match(true, 7, "old"); ok {
		t.Fatal("filter")
	}
	if g, ok := r.Match(true, 7, "text"); !ok || g.SourceEpoch != 99 {
		t.Fatal(g)
	}
	effect := cmdkernel.Effect{Kind: "page.body.ready"}
	if ReplayReady(effect) {
		t.Fatal("missing body")
	}
	feature.BodyFact.Set(&effect.After, &feature.BodySummary{Status: "ready"})
	if !ReplayReady(effect) {
		t.Fatal("ready body missing")
	}
}

func TestPaletteDismissalFollowsSuccessfulSubmissionOrReceipt(t *testing.T) {
	for _, v := range []struct {
		source                  string
		opens, dismiss, success bool
		pending                 int
		deferred, immediate     bool
	}{
		{"button", false, true, true, 0, false, false},
		{"palette", true, true, true, 0, true, false},
		{"palette", false, false, false, 0, false, false},
		{"palette", false, true, true, 1, true, false},
		{"palette", false, true, true, 0, true, true},
		{"palette", false, false, true, 1, false, true},
	} {
		actual := PlanSubmission(v.source, v.opens, v.dismiss)
		if actual.DismissSource != v.deferred || actual.CloseAfterApply(v.success, v.pending) != v.immediate {
			t.Fatal(v, actual)
		}
	}
}
