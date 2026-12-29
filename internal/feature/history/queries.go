package history

import (
	"context"
	"errors"
	"strings"
	"xggit/internal/pagekind"

	"xggit/internal/gitread"
)

// QueryFailure records a submitted request, independently of successful results
// and editable inputs. No result rows, task handles or executor are persisted.
type QueryFailure struct {
	Status   string        `json:"status,omitempty"`
	Scope    *Filter       `json:"scope,omitempty"`
	Kind     string        `json:"kind"`
	Query    gitread.Query `json:"query"`
	Revision string        `json:"revision,omitempty"`
	All      bool          `json:"all"`
	Error    string        `json:"error"`
}

// Queries keeps the last submitted search and its retry state. The applied
// history and code results belong to their respective readers. Only explicit
// submission creates an attempt, including a retry of an identical query.
type Queries struct {
	requested, failed *QueryFailure
	attempt           QueryAttempt
}

// QueryAttempt is an opaque identity, distinct even for identical submissions.
type QueryAttempt struct{ request *QueryFailure }

func (q Queries) Attempt() QueryAttempt { return q.attempt }

func cloneFailure(v *QueryFailure) *QueryFailure {
	if v == nil {
		return nil
	}
	out := *v
	out.Query = v.Query.Clone()
	out.Scope = SubmittedFilter(v.Scope)
	return &out
}

func (q Queries) Failed() *QueryFailure    { return cloneFailure(q.failed) }
func (q Queries) Requested() *QueryFailure { return cloneFailure(q.requested) }

// A pending edit may replace a running history query, never an applied one.
func (q Queries) RunningHistory() *QueryFailure {
	if v := q.requested; v != nil && v.Kind == "history" && v.Status == "running" {
		return q.Requested()
	}
	return nil
}

func (q Queries) Start(request QueryFailure) Queries {
	pending := cloneFailure(&request)
	pending.Status = "running"
	return Queries{requested: pending, attempt: QueryAttempt{pending}}
}

func (q Queries) Settled(attempt QueryAttempt, err error) Queries {
	if attempt.request == nil || attempt != q.attempt {
		return q
	}
	// The slices and scope of an installed request never change.
	next := *q.requested
	q.requested = &next
	if err == nil {
		next.Status, next.Error = "applied", ""
		q.failed = nil
		return q
	}
	next.Status = "failed"
	if errors.Is(err, context.Canceled) {
		next.Status = "interrupted"
	}
	next.Error = err.Error()
	if len(next.Error) > 8192 {
		next.Error = strings.ToValidUTF8(next.Error[:8192], "�") + "…"
	}
	q.failed = q.requested
	return q
}

type RetryContext struct {
	History, Search, Reading, Subset bool
	Revision                         string
}

func (q Queries) RetryDisabled(page RetryContext) string {
	f := q.failed
	switch {
	case f == nil:
		return "没有可重试的失败查询"
	case page.Reading:
		return "请等待读取或恢复完成"
	case f.Kind == "code" && (!page.Search || f.Revision != page.Revision || page.Subset) || f.Kind == "history" && !page.History:
		return "失败查询与当前页面不匹配"
	case f.Kind != "code" && f.Kind != "history":
		return "失败查询类型不受支持"
	}
	return ""
}

// SavedRequest converts in-flight work to retryable intent on a copy.
func (q Queries) SavedRequest() *QueryFailure {
	v := q.Requested()
	if v != nil && v.Status == "running" {
		v.Status = "interrupted"
		v.Error = "查询在保存时尚未完成，请重试"
	}
	return v
}

func RestoreQueries(failed, requested *QueryFailure) Queries {
	if requested != nil && (requested.Status == "interrupted" || requested.Status == "failed") {
		failed = requested
	}
	return Queries{failed: cloneFailure(failed), requested: cloneFailure(requested)}
}

// Retry checks the actual read slots and the applied query, never the
// currently edited draft. The nil-page case uses an empty Queries value.
type RetryPage struct {
	Kind                                        pagekind.Kind
	Revision                                    string
	Primary, Detail, File, List, Source, Subset bool
}

func (p RetryPage) Context() RetryContext {
	return RetryContext{Reading: p.Primary || p.Detail || p.File || p.List || p.Source, Search: p.Kind == pagekind.Search,
		History: p.Kind.Traits().List == pagekind.Commits, Revision: p.Revision, Subset: p.Subset}
}

type FailureState struct {
	QueryFailure
	CanRetry bool   `json:"canRetry"`
	Disabled string `json:"disabledReason,omitempty"`
}

func (q Queries) FailureState(page func() RetryContext) *FailureState {
	failure := q.Failed()
	if failure == nil {
		return nil
	}
	reason := q.RetryDisabled(page())
	return &FailureState{QueryFailure: *failure, CanRetry: reason == "", Disabled: reason}
}

// A failure can surface after the old traversal becomes visible again.
// While a new job owns the slot, never display the previous retry action.
func (q Queries) FilterView(f Filtering, retry func() RetryContext) FilterStatus {
	if f.Busy || q.failed == nil || q.failed.Kind != "history" {
		return f.Status()
	}
	f.Failed, f.Interrupted, f.Retry = true, q.failed.Status == "interrupted", q.RetryDisabled(retry()) == ""
	v := f.Status()
	v.Failure = q.Failed()
	return v
}
func (q Queries) EditBase(s State) gitread.Query {
	if r := q.RunningHistory(); r != nil {
		return ConditionBase(gitread.Query{}, &r.Query, s.follow)
	}
	return ConditionBase(s.Query(), nil, s.follow)
}
func (q Queries) EditScope(baseline func() Filter) Filter {
	if r := q.RunningHistory(); r != nil && r.Scope != nil {
		return *r.Scope
	}
	return baseline()
}
