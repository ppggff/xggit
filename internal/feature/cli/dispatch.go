package cli

import (
	"context"
	"strings"
	"xggit/internal/automation"
)

// Ports are bound once at application startup. They are method expressions,
// never a live UI owner. OnUI must recheck cancellation and local access.
type Reader[H any] func(H, automation.Request) automation.Response
type Ports[H any] struct {
	OnUI                                                 func(H, context.Context, func() automation.Response) automation.Response
	Local                                                func(H, *automation.Request) automation.Response
	Object, UI                                           func(H, context.Context, automation.Request) automation.Response
	Source, Excerpt                                      func(H, context.Context, automation.Request, automation.TodoRequest) automation.Response
	CLI, Collaboration, Context, State, Commands, Result Reader[H]
}
type Dispatcher[H any] struct {
	ports   Ports[H]
	readers map[string]Reader[H]
}

func NewDispatcher[H any](p Ports[H]) Dispatcher[H] {
	if p.OnUI == nil || p.Local == nil || p.Object == nil || p.UI == nil || p.Source == nil || p.Excerpt == nil {
		panic("missing CLI request handler")
	}
	readers := map[string]Reader[H]{
		"cli.status": p.CLI, "cli.ai.register": p.CLI, "cli.ai.rename": p.CLI,
		"cli.todo.list": p.CLI, "cli.todo.show": p.CLI, "cli.todo.create": p.CLI, "cli.todo.reply": p.CLI, "cli.todo.update": p.CLI,
		"collaboration": p.Collaboration, "context": p.Context, "state": p.State, "commands": p.Commands, "result": p.Result, "wait": p.Result,
	}
	for method, handler := range readers {
		if handler == nil {
			panic("missing automation reader: " + method)
		}
	}
	return Dispatcher[H]{ports: p, readers: readers}
}
func (d Dispatcher[H]) Read(h H, req automation.Request) automation.Response {
	if read := d.readers[req.Method]; read != nil {
		return read(h, req)
	}
	return Error("read_only")
}

func (d Dispatcher[H]) Query(ctx context.Context, h H, req automation.Request) automation.Response {
	if err := automation.Validate(req); err != nil {
		return Error("invalid_arguments")
	}
	if req.Method == "cli.object" {
		return d.ports.Object(h, ctx, req)
	}
	if req.Local {
		var failure automation.Response
		failure = d.ports.OnUI(h, ctx, func() automation.Response { return d.ports.Local(h, &req) })
		if failure.Error != nil {
			return failure
		}
	}
	if strings.HasPrefix(req.Method, "cli.ui.") {
		return d.ports.UI(h, ctx, req)
	}
	if req.Method == "cli.git.read" {
		return d.ports.Source(h, ctx, req, automation.TodoRequest{})
	}
	if req.Method == "cli.todo.show" {
		if todo, _ := automation.DecodeTodoRequest(req); todo.WantsSource() {
			return d.ports.Source(h, ctx, req, todo)
		}
	}
	if req.Method == "cli.todo.create" || req.Method == "cli.todo.update" {
		if todo, _ := automation.DecodeTodoRequest(req); todo.WantsExcerpt() {
			return d.ports.Excerpt(h, ctx, req, todo)
		}
	}
	return d.ports.OnUI(h, ctx, func() automation.Response { return d.Read(h, req) })
}
