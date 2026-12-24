package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"reflect"
	"xggit/internal/cmdexec"
)

// requestCommandRoute extends the one registered execution system with a domain
// request type. It does not add fields to cmdexec.Args or another dispatcher.
// The catalog validates the schema against A before any request can execute.
func requestCommandRoute[A, T any](accepts func(string) bool, results []commandResultContract,
	resolve func(*App, string, A) (*T, error),
	start func(*App, cmdexec.Result, *T) (*cmdexec.Execution, error),
	apply func(*App, *cmdexec.Execution) error,
	describe func(*T, A) commandInvocation) commandRoute {
	if accepts == nil || len(results) == 0 || resolve == nil || start == nil || apply == nil || describe == nil || reflect.TypeFor[A]().Kind() != reflect.Struct {
		return commandRoute{}
	}
	return commandRoute{arguments: reflect.TypeFor[A](), accepts: accepts, results: results, prepare: func(a *App, req UICommandRequest, _ cmdexec.Args) (*preparedCommand, error) {
		var args A
		raw := req.Arguments
		if len(raw) == 0 {
			raw = json.RawMessage(`{}`)
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&args); err != nil {
			return nil, &commandPreparationError{"invalid_arguments", fmt.Sprintf("命令参数类型无效：%v", err)}
		}
		if decoder.Decode(&struct{}{}) != io.EOF {
			return nil, &commandPreparationError{"invalid_arguments", "命令参数包含多余内容"}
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
