package cli

import (
	"slices"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
)

// Retain only request IDs. The original command owns the immutable ticket
// including synchronous arrival and later updates from its guarded read.
type ShowLog struct{ ids []string }

func (l ShowLog) Record(result cmdexec.Result) (ShowLog, automation.Response) {
	if result.RequestID == "" {
		if result.Error != nil {
			return l, Error(result.Error.Code)
		}
		return l, Error("target_unavailable")
	}
	tail := l.ids[max(0, len(l.ids)-95):]
	ids := make([]string, len(tail)+1)
	copy(ids, tail)
	ids[len(tail)] = result.RequestID
	return ShowLog{ids}, automation.Response{}
}
func (l ShowLog) Contains(id string) bool { return slices.Contains(l.ids, id) }

type ShowPage struct {
	State  Data
	Page   string
	Source bool
	Rows   func(string) []int
}

func (l ShowLog) Result(id string, ticket func(string) *ShowTicket, g Scope, actor collaboration.Actor, contentRead bool,
	allowed func(string) bool, lookup func(string) (cmdexec.Result, bool), current func() ShowPage) automation.Response {
	if !l.Contains(id) {
		return Error("not_found")
	}
	d := ticket(id)
	if d == nil || !g.CanWrite() || !SameActor(d.actor, actor) || !allowed(d.repo) || d.source && !contentRead {
		return Error("not_found")
	}
	result, ok := lookup(id)
	if !ok {
		return Error("not_found")
	}
	response := ShowProjection{SchemaVersion: 1, Status: result.Status, Operation: id, Page: d.arrived}
	switch {
	case result.Error != nil:
		response.Reason = result.Error.Code
		if response.Reason == "execution_failed" && d.rejection != "" {
			response.Reason = d.rejection
		}
	case result.Status == "completed" && response.Page != "":
		response.Status = "arrived"
	case result.Status == "completed":
		response.Status, response.Reason = "failed", "target_unavailable"
	}
	if actor.ClientID == collaboration.LocalCLI {
		out := Data{"status": response.Status, "operationId": id, "command": "ui.show", "page": response.Page}
		if response.Reason != "" {
			out["reason"] = response.Reason
		}
		if response.Status == "arrived" {
			out["status"] = "completed"
			here := current()
			out["current"] = here.State
			out["stillCurrent"] = here.Page == response.Page
			if d.source {
				if lines := d.requestedLines(here, here.Page == response.Page); lines != nil {
					out["requestedLines"] = lines
				}
			}
		}
		v := ObjectOK(out)
		v.Ready = response.Status != "running" && response.Status != "queued" && response.Status != "accepted"
		return v
	}
	return Response(response, response.Status != "running" && response.Status != "queued" && response.Status != "accepted")
}

func (d *ShowTicket) requestedLines(here ShowPage, stillCurrent bool) Data {
	start, end, side := d.target.Start, d.target.End, d.target.Side
	if a := d.target.Anchor; a.Kind == "line" {
		start, end, side = a.Line, a.EndLine, a.Side
	}
	if start <= 0 {
		return nil
	}
	visibility := "unverified"
	if stillCurrent {
		if here.Source {
			side = "source"
		}
		if rows := here.Rows(side); len(rows) > 0 {
			visibility = "outside"
			if slices.Contains(rows, start) {
				visibility = "start_visible"
			}
		}
	}
	return Data{"start": start, "end": end, "visibility": visibility}
}
