package app

import (
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
)

func TestPageIsolationAppliedRefreshKeepsNewScopeIntent(t *testing.T) {
	a, p, wait, main, topic := referenceFixture(t)
	s := a.current()
	readRun(t, a, wait, "history.scope", cmdexec.Args{Page: p.id, Mode: "only", Target: main})
	applied := cloneFilterState(p.appliedFilter)
	p.referenceMode = "selected"
	p.included = map[string]bool{topic: true}
	p.draft = p.draft.WithText("unsubmitted draft")
	p.failedQuery = &QueryFailure{Kind: "history", Status: "failed", Scope: &filterState{ReferenceMode: "selected", Included: cloneFlags(p.included)}, Error: "fixture failure"}
	before := captureInputs(p)
	prepareHistoryRefresh(p)
	q := restoreHistoryQuery(s, p, *p.listTarget(), a.historyBatchSize())
	context := *p
	context.referenceMode = applied.ReferenceMode
	context.included, context.hidden = applied.Included, applied.Hidden
	if !reflect.DeepEqual(q.Tips, s.tips(&context)) {
		t.Fatal("refresh submitted failed scope instead of Applied")
	}
	if !p.included[topic] || p.failedQuery == nil || !reflect.DeepEqual(before, captureInputs(p)) {
		t.Fatal("refresh erased requested range or draft")
	}
	saved := decodeAppSavedPage(encodeAppSavedPage(capturePage(p)))
	restored := newPage(p.repo, "restored", "history")
	applyPageInputs(restored, saved)
	if !restored.included[topic] || !restored.appliedFilter.Included[main] {
		t.Fatal("durable state collapsed requested and applied ranges")
	}
}

func TestPageIsolationPendingQueryRestoresAsRetryableIntent(t *testing.T) {
	_, p, _ := readingFixture(t)
	request := QueryFailure{Kind: "history", Query: gitread.Query{Text: "submitted"}, Scope: &filterState{ReferenceMode: "selected", Included: map[string]bool{"refs/heads/topic": true}}}
	trackQuery(p, request)
	p.draft = p.draft.WithText("new unsubmitted draft")
	saved := decodeAppSavedPage(encodeAppSavedPage(capturePage(p)))
	if p.requestedQuery.Status != "running" || saved.RequestedQuery.Status != "interrupted" {
		t.Fatal("serialization mutated live task or lost interrupted intent")
	}
	restored := newPage(p.repo, "restored", "history")
	applyPageInputs(restored, saved)
	if restored.failedQuery == nil || restored.failedQuery.Query.Text != "submitted" || restored.draft.Text() != "new unsubmitted draft" || retryQueryDisabled(restored) != "" {
		t.Fatal("cold restore lost retry or submitted live draft")
	}
	p.historyJob.Stop()
	if p.requestedQuery.Status != "interrupted" || p.failedQuery == nil {
		t.Fatal("cancel silently discarded user intent")
	}
}

func TestPageIsolationRefreshDefersRunningQuery(t *testing.T) {
	a, p, queue := historyReadFixture(t)
	s := a.current()
	query := a.ExecuteUICommand(commandRequest("history.search", string(cmdexec.EncodeArgs(cmdexec.Args{Page: p.id, Query: cmdexec.Text("First"), Kind: "message"}))))
	if query.Status != "accepted" {
		t.Fatalf("query: %s %+v", query.Status, query.Error)
	}
	request := p.requestedQuery
	generation := p.historyJob.Seq
	p.draft = p.draft.WithText("new unsubmitted draft")
	refreshed := a.ExecuteUICommand(commandRequest("page.refresh", string(cmdexec.EncodeArgs(cmdexec.Args{Page: p.id}))))
	if refreshed.Status != "completed" || !p.refreshPending || p.requestedQuery != request || p.historyJob.Seq != generation {
		t.Fatalf("refresh interrupted pending query: %s %+v", refreshed.Status, refreshed.Error)
	}
	query = waitReadLifecycle(t, a, queue, query)
	if query.Status != "completed" || p.query.Text != "First" || p.draft.Text() != "new unsubmitted draft" {
		t.Fatal("query terminal or draft lost", query.Status)
	}
	a.maintainExternalReads()
	externalDrain(t, a, p, queue)
	a.maintainExternalReads()
	externalDrain(t, a, p, queue)
	if p.refreshPending || p.externalDirty || p.query.Text != "First" || p.draft.Text() != "new unsubmitted draft" || s.current() != p {
		t.Fatal("deferred refresh did not preserve applied and draft")
	}
}
