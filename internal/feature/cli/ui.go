package cli

import (
	"slices"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
)

type UIHandlers[H, G any] struct {
	State      func(H, automation.Request, automation.UIRequest, G, bool) automation.Response
	Find       func(H, automation.Request, automation.UIRequest, G) automation.Response
	FindResult func(H, automation.Request, string, G) automation.Response
	Show, Mark func(H, automation.Request, automation.UIRequest, G, collaboration.Actor) automation.Response
	Result     func(H, string, G, collaboration.Actor) automation.Response
}
type UIRequest[H, G any] struct {
	Host              H
	Grant             G
	Request           automation.Request
	View              automation.UIRequest
	Actor             collaboration.Actor
	Registered, Write bool
}
type UIRoutes[H, G any] struct {
	entries map[string]func(UIRequest[H, G]) automation.Response
}

func RegisterUI[H, G any](ports UIHandlers[H, G]) UIRoutes[H, G] {
	if ports.State == nil || ports.Find == nil || ports.FindResult == nil || ports.Show == nil || ports.Mark == nil || ports.Result == nil {
		panic("incomplete CLI UI registration")
	}
	mark := func(r UIRequest[H, G]) automation.Response {
		return ports.Mark(r.Host, r.Request, r.View, r.Grant, r.Actor)
	}
	return UIRoutes[H, G]{entries: map[string]func(UIRequest[H, G]) automation.Response{
		"cli.ui.state": func(r UIRequest[H, G]) automation.Response {
			return ports.State(r.Host, r.Request, r.View, r.Grant, r.Registered)
		},
		"cli.ui.find": func(r UIRequest[H, G]) automation.Response { return ports.Find(r.Host, r.Request, r.View, r.Grant) },
		"cli.ui.find.result": func(r UIRequest[H, G]) automation.Response {
			return ports.FindResult(r.Host, r.Request, r.View.Operation, r.Grant)
		},
		"cli.ui.show": func(r UIRequest[H, G]) automation.Response {
			if !r.Write {
				return Error("permission_denied")
			}
			return ports.Show(r.Host, r.Request, r.View, r.Grant, r.Actor)
		},
		"cli.ui.result": func(r UIRequest[H, G]) automation.Response {
			return ports.Result(r.Host, r.View.Operation, r.Grant, r.Actor)
		},
		"cli.ui.mark.set": mark, "cli.ui.mark.get": mark, "cli.ui.mark.clear": mark,
	}}
}
func (routes UIRoutes[H, G]) Execute(r UIRequest[H, G]) automation.Response {
	if r.Request.Method != "cli.ui.state" && !r.Registered {
		return Error("permission_denied")
	}
	if run := routes.entries[r.Request.Method]; run != nil {
		return run(r)
	}
	return Error("invalid_arguments")
}

type Readiness struct{ Unavailable, Pending, Failed, Restoring bool }

func (r Readiness) Status(current string) (string, string) {
	switch {
	case r.Unavailable:
		return "unavailable", "repository_unavailable"
	case r.Pending:
		return "loading", "reading_pending"
	case r.Failed:
		return "failed", "reading_failed"
	case r.Restoring:
		return "loading", "reading_pending"
	}
	return current, ""
}
func (v View[W]) CanReadSelection(enabled, hidden bool) bool {
	return enabled && v.View != "" && v.Readiness == "ready" && !hidden
}
func (v View[W]) CanReadTargets(include []string) bool {
	return slices.Contains(include, "targets") && v.View != "" && v.Readiness == "ready"
}
func (v View[W]) Response() automation.Response { return Response(v, v.Readiness != "loading") }
