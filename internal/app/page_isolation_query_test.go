package app

import (
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature/history"
	"xggit/internal/gitread"
	"xggit/internal/preferences"
)

func TestPageIsolationAppliedRefreshKeepsNewScopeIntent(t *testing.T) {
	a, p, wait, main, topic := referenceFixture(t)
	s := a.current()
	readRun(t, a, wait, "history.scope", historyMenuInput{Page: p.ID(), Mode: "only", Target: main})
	applied := history.SubmittedFilter(p.timeline.AppliedFilter())
	p.timeline = p.timeline.WithReferenceMode("selected")
	p.timeline = p.timeline.WithIncluded(map[string]bool{topic: true})
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("unsubmitted draft"))
	p.queries = history.RestoreQueries(&QueryFailure{Kind: "history", Status: "failed", Scope: &filterState{ReferenceMode: "selected", Included: history.ActiveFlags(p.timeline.Included())}, Error: "fixture failure"}, nil)
	before := captureInputs(p)
	prepareHistoryRefresh(p)
	q := restoreHistoryQuery(s, p, *p.listTarget(), preferences.HistoryPageSize(a.prefs.HistoryBatch))
	context := *p
	context.timeline = context.timeline.WithReferenceMode(applied.ReferenceMode)
	context.timeline = context.timeline.WithIncluded(applied.Included).WithHidden(applied.Hidden)
	if !reflect.DeepEqual(q.Tips, s.tips(&context)) {
		t.Fatal("refresh submitted failed scope instead of Applied")
	}
	if !p.timeline.Included()[topic] || p.queries.Failed() == nil || !reflect.DeepEqual(before, captureInputs(p)) {
		t.Fatal("refresh erased requested range or draft")
	}
	saved := checkpoints.page.Decoded(checkpoints.page.Encoded(capturePage(p)))
	restored := newPage(p.repo, "restored", "history")
	applyPageInputs(restored, saved)
	if !restored.timeline.Included()[topic] || !restored.timeline.AppliedFilter().Included[main] {
		t.Fatal("durable state collapsed requested and applied ranges")
	}
}

func TestPageIsolationPendingQueryRestoresAsRetryableIntent(t *testing.T) {
	_, p, _ := readingFixture(t)
	request := QueryFailure{Kind: "history", Query: gitread.Query{Text: "submitted"}, Scope: &filterState{ReferenceMode: "selected", Included: map[string]bool{"refs/heads/topic": true}}}
	trackQuery(p, request)
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("new unsubmitted draft"))
	saved := checkpoints.page.Decoded(checkpoints.page.Encoded(capturePage(p)))
	if p.queries.Requested().Status != "running" || saved.RequestedQuery.Status != "interrupted" {
		t.Fatal("serialization mutated live task or lost interrupted intent")
	}
	restored := newPage(p.repo, "restored", "history")
	applyPageInputs(restored, saved)
	if restored.queries.Failed() == nil || restored.queries.Failed().Query.Text != "submitted" || restored.timeline.Draft().Text() != "new unsubmitted draft" || retryQueryDisabled(restored) != "" {
		t.Fatal("cold restore lost retry or submitted live draft")
	}
	p.primaryJob.Stop()
	if p.queries.Requested().Status != "interrupted" || p.queries.Failed() == nil {
		t.Fatal("cancel silently discarded user intent")
	}
}

func TestPageIsolationRefreshDefersRunningQuery(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	s := a.current()
	query := a.ExecuteUICommand(commandRequest("history.search", string(cmdexec.EncodeArgs(termExample{Page: p.ID(), Query: cmdexec.Text("First"), Kind: "message"}))))
	if query.Status != "accepted" {
		t.Fatalf("query: %s %+v", query.Status, query.Error)
	}
	request := p.queries.Attempt()
	generation := p.primaryJob.Seq
	p.timeline = p.timeline.WithDraft(p.timeline.Draft().WithText("new unsubmitted draft"))
	refreshed := a.ExecuteUICommand(commandRequest("page.refresh", string(cmdexec.EncodeArgs(cmdexec.Address{Page: p.ID()}))))
	if refreshed.Status != "completed" || !p.refreshPending || p.queries.Attempt() != request || p.primaryJob.Seq != generation {
		t.Fatalf("refresh interrupted pending query: %s %+v", refreshed.Status, refreshed.Error)
	}
	query = waitReadLifecycle(t, a, queue, query)
	if query.Status != "completed" || p.timeline.Query().Text != "First" || p.timeline.Draft().Text() != "new unsubmitted draft" {
		t.Fatal("query terminal or draft lost", query.Status)
	}
	a.maintainExternalReads()
	externalDrain(t, a, p, queue)
	a.maintainExternalReads()
	externalDrain(t, a, p, queue)
	if p.refreshPending || p.externalDirty || p.timeline.Query().Text != "First" || p.timeline.Draft().Text() != "new unsubmitted draft" || s.current() != p {
		t.Fatal("deferred refresh did not preserve applied and draft")
	}
}
