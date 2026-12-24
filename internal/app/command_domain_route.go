package app

import (
	"context"
	"fmt"
	"reflect"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// requestCommandRoute extends the one registered execution system with a domain
// request type. It does not add fields to cmdexec.Args or another dispatcher.
// The catalog validates the schema against A before any request can execute.
func requestCommandRoute[A, T any](accepts func(string) bool, results []feature.ResultID,
	resolve func(*App, string, A) (*T, error),
	start func(*App, cmdexec.Result, *T) (*cmdexec.Execution, error),
	apply func(*App, *cmdexec.Execution) error,
	describe func(*T, A) commandInvocation) commandRoute {
	if accepts == nil || len(results) == 0 || resolve == nil || start == nil || apply == nil || describe == nil || reflect.TypeFor[A]().Kind() != reflect.Struct {
		return commandRoute{}
	}
	return commandRoute{arguments: reflect.TypeFor[A](), accepts: accepts, results: results, prepare: func(a *App, req UICommandRequest, _ cmdexec.Args) (*preparedCommand, error) {
		args, err := feature.Decode[A](req.Arguments)
		if err != nil {
			return nil, err
		}
		intent, err := resolve(a, req.ID, args)
		if err != nil {
			return nil, err
		}
		if intent == nil {
			return nil, fmt.Errorf("missing formal target: %s", req.ID)
		}
		return prepareTypedCommand(a, intent, start, apply, describe(intent, args))
	}}
}

// registeredFeature is a feature bound to the application. Its commands run
// through the same routes as the application's own.
type registeredFeature struct {
	name     string
	states   []feature.StateContract
	commands []featureCommand
	parts    []feature.Part
}

type featureCommand struct {
	feature.Definition
	available func(*App) string // nil when the named shared rules are enough
	route     commandRoute
}

func featureHandler(id string) commandHandler { return commandHandler("feature:" + id) }

func bindFeature[H feature.Host](f feature.Feature[H], host func(*App) H) registeredFeature {
	out := registeredFeature{name: f.Name, states: f.States, parts: f.Parts}
	for _, c := range f.Commands {
		bound := featureCommand{Definition: c.Definition}
		if available := c.Available(); available != nil {
			bound.available = func(a *App) string { return available(host(a)) }
		}
		bound.route = commandRoute{arguments: c.Arguments(), accepts: commandIDs(c.ID), results: []feature.ResultID{c.Result}, prepare: func(a *App, req UICommandRequest, _ cmdexec.Args) (*preparedCommand, error) {
			if a.closing {
				return nil, fmt.Errorf("应用正在关闭")
			}
			h := host(a)
			intent, err := c.Prepare(h, req.Arguments)
			if err != nil {
				return nil, err
			}
			if intent == nil {
				return nil, fmt.Errorf("missing formal target: %s", req.ID)
			}
			return &preparedCommand{
				start: func(result cmdexec.Result) (*cmdexec.Execution, error) {
					k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Target: intent.Target()})
					if err != nil {
						return nil, err
					}
					return cmdexec.New(result, k, intent), nil
				},
				apply:      func(_ *App, e *cmdexec.Execution) error { return intent.Apply(h, e) },
				invocation: commandInvocation{applicationControl: c.ApplicationControl},
			}, nil
		}}
		out.commands = append(out.commands, bound)
	}
	return out
}
