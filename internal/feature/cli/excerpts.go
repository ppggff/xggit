package cli

import (
	"context"
	"slices"
	"strings"
	"time"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/sourceread"
)

// Git/excerpt I/O runs off the event thread. A second admission prevents a
// delayed read from saving a replaced mark, binding, or revoked authorization.
type excerpt struct {
	index      int
	binding    SourceBinding
	repository string
	target     sourceread.Target
	runner     *gitread.Binding
	result     string
}

// Excerpts owns the detached Git inputs and results. All callbacks into
// the window finish before reading begins. Publish asks for fresh services.
type Excerpts struct {
	initial compositePlan
	reads   []excerpt
}

func (h Todos) prepare(req automation.Request, r automation.TodoRequest) (TodoScope, collaboration.Actor, compositePlan, *collaboration.Result, automation.Response) {
	scope, grant, failure := h.Admit(req.Instance, req, r)
	if failure.Error != nil {
		return scope, collaboration.Actor{}, compositePlan{}, nil, failure
	}
	author := scope.Author
	actor := grant.Actor(author)
	plan, existing, err := h.planComposite(scope, actor, req.Method, r)
	if err != nil {
		return scope, actor, plan, nil, TodoFailure(err)
	}
	return scope, actor, plan, existing, automation.Response{}
}
func (e *Excerpts) Prepare(h Todos, req automation.Request, r automation.TodoRequest, bind func(gitread.Executor) (*gitread.Binding, error)) automation.Response {
	scope, _, plan, previous, failure := h.prepare(req, r)
	if failure.Error != nil {
		return failure
	}
	if previous != nil {
		return h.Receipt(scope, plan.command, r.RequestKey, *previous)
	}
	e.initial = plan
	for i, input := range r.Items {
		if !input.Excerpt {
			continue
		}
		source := plan.command.ItemChanges[i].Item.Source
		probe := excerpt{index: i, repository: plan.command.Repository, target: SavedTodoTarget(source)}
		var err error
		probe.binding, err = h.Sources.Default(probe.repository)
		if err != nil {
			return TodoFailure(err)
		}
		if probe.binding.Identity != source.Identity {
			return Error("source_changed")
		}
		probe.runner, err = bind(probe.binding.Executor)
		if err != nil {
			return TodoFailure(err)
		}
		e.reads = append(e.reads, probe)
	}
	return automation.Response{}
}
func (e *Excerpts) Read(ctx context.Context) automation.Response {
	readCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	for i := range e.reads {
		p := &e.reads[i]
		result := sourceread.Read(readCtx, p.runner, p.binding.Location, p.binding.Identity, p.target, 0)
		if result.Status != "current" {
			return Error(result.Status)
		}
		if result.Truncated || len(result.Lines) == 0 || len(result.Lines) > collaboration.MaxTodoExcerptLines {
			return Error("excerpt_too_large")
		}
		lines := make([]string, len(result.Lines))
		for i, line := range result.Lines {
			lines[i] = line.Text
		}
		p.result = strings.Join(lines, "\n")
		if len(p.result) > collaboration.MaxTodoItemExcerpt {
			return Error("excerpt_too_large")
		}
	}
	return automation.Response{}
}

func (e *Excerpts) Publish(h Todos, req automation.Request, r automation.TodoRequest) automation.Response {
	scope, actor, plan, previous, failure := h.prepare(req, r)
	if failure.Error != nil {
		return failure
	}
	if previous != nil {
		return h.Receipt(scope, plan.command, r.RequestKey, *previous)
	}
	if !scope.ContentRead || !slices.Equal(plan.command.ItemChanges, e.initial.command.ItemChanges) {
		return Error("source_changed")
	}
	for _, read := range e.reads {
		if !h.Sources.Current(read.repository, read.binding) {
			return Error("source_changed")
		}
		plan.command.ItemChanges[read.index].Item.Excerpt = read.result
	}
	return h.submit(scope, actor, plan.commandID, plan.command, r.RequestKey)
}
