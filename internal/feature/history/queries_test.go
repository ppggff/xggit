package history

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"xggit/internal/gitread"
)

func TestQueryAttemptOwnsRequestUntilSuperseded(t *testing.T) {
	request := QueryFailure{Kind: "history", Query: gitread.Query{Tips: []string{"one"}}, Scope: &Filter{Context: []string{"list"}, Included: map[string]bool{"a": true, "b": false}, Query: gitread.Query{Exact: []string{"two"}}}}
	var empty Queries
	if empty.SavedRequest() != nil || empty.Failed() != nil || empty.Settled(QueryAttempt{}, nil) != empty {
		t.Error("empty query")
	}
	first := empty.Start(request)
	retry := first.Start(request)
	request.Query.Tips[0] = "changed"
	request.Scope.Context[0] = "changed"
	if h := first.RunningHistory(); h == nil || h.Query.Tips[0] != "one" || empty.RunningHistory() != nil || first.Start(QueryFailure{Kind: "code"}).RunningHistory() != nil {
		t.Fatal(h)
	}
	running := first.Requested()
	if first.Attempt() == retry.Attempt() || retry.Settled(first.Attempt(), errors.New("old")) != retry || running.Status != "running" || running.Query.Tips[0] != "one" || running.Scope.Context[0] != "list" || len(running.Scope.Included) != 1 || running.Scope.Hidden == nil {
		t.Fatal(running)
	}
	running.Scope.Query.Exact[0] = "changed"
	running.Scope.Included["a"] = false
	snapshot := first.SavedRequest()
	if snapshot.Status != "interrupted" || snapshot.Error != "查询在保存时尚未完成，请重试" || snapshot.Scope.Query.Exact[0] != "two" || !snapshot.Scope.Included["a"] || first.Requested().Status != "running" {
		t.Error(snapshot)
	}
	failed := first.Settled(first.Attempt(), fmt.Errorf("stop: %w", context.Canceled))
	if f := failed.Failed(); f.Status != "interrupted" || f.Error != "stop: context canceled" || first.Failed() != nil || failed.Start(request).Failed() != nil {
		t.Error(f)
	}
	restored := RestoreQueries(&QueryFailure{Error: "old"}, snapshot)
	snapshot.Query.Tips[0] = "changed"
	if restored.Failed().Query.Tips[0] != "one" || restored.Requested().Query.Tips[0] != "one" || restored.Settled(first.Attempt(), nil) != restored || restored.Attempt() != (QueryAttempt{}) {
		t.Fatal("restored a live request")
	}
	done := retry.Settled(retry.Attempt(), nil)
	if done.RunningHistory() != nil || done.SavedRequest().Status != "applied" || done.Requested().Error != "" || done.Failed() != nil || retry.Requested().Status != "running" {
		t.Error(done)
	}
	if applied := failed.Settled(first.Attempt(), nil); applied.Failed() != nil || applied.Requested().Error != "" || applied.Requested().Status != "applied" {
		t.Error(applied)
	}
	for _, msg := range []string{"error", strings.Repeat("x", 8192), strings.Repeat("中", 3000)} {
		f := retry.Settled(retry.Attempt(), errors.New(msg))
		v := f.Failed()
		if v.Status != "failed" || !utf8.ValidString(v.Error) || (len(msg) <= 8192 && v.Error != msg) || (len(msg) > 8192 && v.Error != strings.Repeat("中", 2730)+"�…") {
			t.Error("wrong error", len(v.Error))
		}
		v.Query.Tips[0] = "external"
		if f.Requested().Query.Tips[0] != "one" || f.Failed().Query.Tips[0] != "one" {
			t.Error("aliased failure")
		}
	}
	if got := RestoreQueries(&QueryFailure{Error: "first"}, &QueryFailure{Status: "failed", Error: "second"}).Failed(); got.Error != "second" {
		t.Error(got)
	}
	if got := RestoreQueries(&QueryFailure{Error: "first"}, done.Requested()).Failed(); got.Error != "first" {
		t.Error(got)
	}
}

func TestRetryMatchesPageAndOriginalRevision(t *testing.T) {
	available := RetryContext{History: true}
	if (Queries{}).RetryDisabled(available) != "没有可重试的失败查询" {
		t.Error("no failure")
	}
	for _, tc := range []struct {
		kind string
		page RetryContext
		want string
	}{
		{"history", available, ""}, {"history", RetryContext{}, "失败查询与当前页面不匹配"},
		{"code", RetryContext{Reading: true}, "请等待读取或恢复完成"},
		{"code", RetryContext{Search: true, Revision: "a"}, ""},
		{"code", RetryContext{Revision: "a"}, "失败查询与当前页面不匹配"},
		{"code", RetryContext{Search: true, Revision: "a", Subset: true}, "失败查询与当前页面不匹配"},
		{"code", RetryContext{Search: true, Revision: "b"}, "失败查询与当前页面不匹配"},
		{"other", available, "失败查询类型不受支持"},
	} {
		v := RestoreQueries(&QueryFailure{Kind: tc.kind, Revision: "a"}, nil)
		if got := v.RetryDisabled(tc.page); got != tc.want {
			t.Error(tc, got)
		}
	}
}
