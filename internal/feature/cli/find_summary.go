package cli

import (
	"time"
	"xggit/internal/automation"
	"xggit/internal/gitread"
)

type BackgroundSearch struct {
	Paused, Reading, Current, Hidden, Complete bool
	Done, Total, Attempt                       int
	Failure                                    string
	Retry                                      time.Time
}

func (v BackgroundSearch) Describe(next func() string) Data {
	out := Data{"status": "idle", "paused": v.Paused}
	if v.Reading || !v.Current {
		return out
	}
	out["loaded"], out["total"], out["hidden"], out["attempt"] = v.Done, v.Total, v.Hidden, v.Attempt
	if v.Complete {
		out["status"], out["loaded"] = "complete", v.Total
		return out
	}
	action := next()
	if action != "" {
		out["action"] = action
	}
	switch action {
	case "resume":
		out["status"] = "paused"
	case "pause":
		out["status"] = "running"
	case "retry":
		out["status"], out["error"] = "failed", v.Failure
		if !v.Retry.IsZero() {
			out["status"], out["retryAt"] = "retrying", v.Retry
		}
	}
	return out
}

// The window itself has the public history wire format. Only the count and
// its known flag are needed to decide whether it may be disclosed.
type FilterView[W any] struct {
	Status, Action string
	Failure        *string
	Window         *W
	Total          int
	Known          bool
}
type LocateView struct {
	Status, Action, Failure string
	Incomplete              bool
}
type RequestedFilter struct {
	Kind, Status string
	Query        gitread.Query
}
type HistorySearch[W any] struct {
	Filter         FilterView[W]
	Query          gitread.Query
	Requested      *RequestedFilter
	Progress, Scan *gitread.HistoryProgress
	Locate         LocateView
	Terms          []gitread.HistoryTerm
	Invalid        error
	Enabled        bool
}

func (q HistorySearch[W]) Describe(view FindView[W], background Data) Data {
	filter := q.DescribeFilter()
	l := q.Locate
	locate := Terms(q.Terms)
	Progress(locate, l.Status, q.Scan)
	if l.Action == "retry" {
		locate["canRetry"] = true
	}
	if l.Status == "failed" || l.Status == "canceled" {
		locate["error"] = l.Failure
	}
	if l.Status == "invalid" {
		locate["error"] = q.Invalid.Error()
	}
	if view.Availability == "available" {
		locate["matchCount"], locate["currentIndex"], locate["currentTarget"] = view.Count, view.Index, view.Target
	} else {
		view.Mode = "filter"
		if q.Enabled {
			view.Mode = "locate"
		}
	}
	return Data{"availability": view.Availability, "mode": view.Mode, "viewToken": view.ViewToken, "filter": filter, "locate": locate, "background": background}
}

func (q HistorySearch[W]) DescribeFilter() Data {
	filter := FilterDescription(q.Query)
	state := q.Filter
	Progress(filter, state.Status, q.Progress)
	if state.Action == "cancel" {
		filter["canCancel"] = true
	}
	w := state.Window
	filter["window"] = w
	if filter["complete"] == true && state.Known {
		filter["matchCount"] = state.Total
	}
	if r := q.Requested; r != nil && r.Kind == "history" && r.Status != "applied" {
		filter["requested"] = FilterDescription(r.Query)
	}
	if f := state.Failure; f != nil {
		filter["canRetry"] = state.Action == "retry"
		if state.Status == "failed" {
			filter["error"] = *f
		}
	}
	return filter
}

func (v FindView[W]) SearchResponse(r *automation.UIFindRequest, simple bool, background func() Data, filterView func() FilterView[W], locate func() LocateView) automation.Response {
	if v.Availability != "available" {
		return Error(v.Availability)
	}
	if simple {
		return Response(v, true)
	}
	// The lightweight view describes locate. A response for a different
	// scope must only offer that scope's own retry action.
	v.CanRetry = false
	switch {
	case r.Scope == "background":
		v.Scope = "background"
		v.Background = background()
		return Response(v, true)
	case r.Scope == "filter" || r.Action == "convert":
		if v.Mode == "locate" {
			v.LocateStatus = v.Status
		}
		filter := filterView()
		v.Status = filter.Status
		// Mode describes the foreground editor. Scope describes the count.
		v.Scope, v.Index, v.Target = "filter", 0, nil
		// Replacing the list invalidates the locate scan. Wait for its final
		// revision before handing a guarded client the next view token.
		if v.Status == "complete" && v.LocateStatus == "running" {
			v.Status = "running"
		}
		v.Window = filter.Window
		v.Count = -1
		if v.Status == "complete" && filter.Known {
			v.Count = filter.Total
		}
		if f := filter.Failure; f != nil {
			v.CanRetry = filter.Action == "retry"
			if filter.Status == "failed" {
				v.Error = *f
			}
		}
		v.Incomplete = v.Status != "complete"
	default:
		v.Scope = "locate"
		l := locate()
		v.Status, v.Error, v.CanRetry, v.Incomplete = l.Status, l.Failure, l.Action == "retry", l.Incomplete
	}
	return Response(v, v.Status != "running")
}
