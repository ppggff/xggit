package catalog

import (
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
)

func TestReloadRequiresMatchingReceiptAndAllChildTasks(t *testing.T) {
	receipt := func(page, status string) []cmdkernel.Receipt {
		effect := cmdkernel.Effect{Kind: "page.restored"}
		if page != "" {
			effect.After.Facts = cmdkernel.Facts{feature.LifecycleFact.Of(&feature.LifecycleSummary{PageID: page})}
		}
		if status != "" {
			effect.Kind = "page.body." + status
			effect.After.Facts = append(effect.After.Facts, feature.BodyFact.Of(&feature.BodySummary{Status: status}))
		}
		return []cmdkernel.Receipt{{Effects: []cmdkernel.Effect{effect}}}
	}
	var p ReloadProgress
	p.Expect(2)
	if p.Owns(true, 2) || !p.Owns(true, 3) || !p.Owns(false, 7) {
		t.Fatal("discovery generation")
	}
	p.Observe("p", pagekind.History, receipt("p", "ready"))
	if p.Prepared() || p.WaitingForTasks() || p.Settle(nil) {
		t.Fatal("uninstalled target")
	}
	slot := &cmdexec.Slot{Seq: 4, Completed: true}
	slot.Command = &cmdexec.Task{Slot: slot, Generation: 4}
	p.Track(slot)
	p.Install(false)
	for _, result := range [][]cmdkernel.Receipt{receipt("", "ready"), receipt("other", "ready"), receipt("p", "failed"), receipt("p", "")} {
		p.Observe("p", pagekind.History, result)
		if !p.Prepared() || !p.Watching() || p.WaitingForTasks() {
			t.Fatal("wrong receipt", result)
		}
	}
	p.Observe("p", pagekind.History, receipt("p", "ready"))
	if !p.WaitingForTasks() || p.Settle(nil) || p.Watching() {
		t.Fatal("incomplete child promoted")
	}
	if !p.Settle(slot.Command) || p.Settle(slot.Command) || p.WaitingForTasks() {
		t.Fatal("settled more than once")
	}
	p.Release()
	if len(p.tasks) != 0 {
		t.Fatal("lease retained")
	}
	for _, kind := range []pagekind.Kind{pagekind.Search, pagekind.Todo} {
		var blank ReloadProgress
		blank.Install(kind == pagekind.Search)
		blank.Observe("p", kind, receipt("p", ""))
		if !blank.WaitingForTasks() || blank.Settle(nil) {
			t.Fatal(kind)
		}
	}
	result := SourceResult{}
	if result.WithReload(0, 0).ReadingReady || result.WithReload(3, 2).ReadingReady || !result.WithReload(2, 2).ReadingReady {
		t.Fatal("wrong readiness")
	}
}

func TestReadingDeliveredSeparatesIdentityAndContent(t *testing.T) {
	dest := cmdkernel.Target{Owner: cmdkernel.Owner{PageID: "wanted"}}
	feature.BodyFact.Set(&dest, &feature.BodySummary{Status: "ready", Kind: "blame"})
	for _, tc := range []struct {
		receipt, page, status string
		kind                  pagekind.Kind
		want                  bool
	}{
		{"page.body.ready", "", "ready", pagekind.Blame, false},
		{"page.body.ready", "elsewhere", "ready", pagekind.Blame, false},
		{"history.selection.applied", "wanted", "ready", pagekind.History, false},
		{"page.restored", "wanted", "", pagekind.Blame, false},
		{"page.restored", "wanted", "ready", pagekind.Blame, true},
		{"page.body.failed", "wanted", "failed", pagekind.Blame, false},
		{"page.body.ready", "wanted", "failed", pagekind.Blame, false},
		{"page.restored", "wanted", "", pagekind.Tag, false},
		{"page.body.ready", "wanted", "ready", pagekind.Tag, true},
		{"page.restored", "wanted", "", pagekind.Search, false},
		{"page.restored", "wanted", "", pagekind.Todo, true},
	} {
		next := dest.Clone()
		if tc.page != "" {
			feature.LifecycleFact.Set(&next, &feature.LifecycleSummary{PageID: tc.page})
		}
		if tc.status != "" {
			feature.BodyFact.Set(&next, &feature.BodySummary{Status: tc.status, Kind: string(tc.kind)})
		} else {
			next.Facts = cmdkernel.Facts{feature.LifecycleFact.Of(&feature.LifecycleSummary{PageID: tc.page})}
		}
		receipts := []cmdkernel.Receipt{{Effects: []cmdkernel.Effect{{Kind: tc.receipt, After: next}}}}
		if ReadingDelivered("wanted", tc.kind, false, receipts) != tc.want {
			t.Error(tc)
		}
	}
}
