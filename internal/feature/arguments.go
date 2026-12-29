package feature

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// Rejection is a command refused before it starts, with the code callers see.
type Rejection struct {
	Code, Message string
}

func (e *Rejection) Error() string { return e.Message }

// Decode reads a command's arguments and refuses fields that A does not have.
func Decode[A any](raw json.RawMessage) (A, error) {
	var args A
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&args); err != nil {
		return args, &Rejection{Code: "invalid_arguments", Message: fmt.Sprintf("命令参数类型无效：%v", err)}
	}
	if decoder.Decode(&struct{}{}) != io.EOF {
		return args, &Rejection{Code: "invalid_arguments", Message: "命令参数包含多余内容"}
	}
	return args, nil
}

// RejectionCode is the code a preparation gave for its refusal.
func RejectionCode(err error) string {
	if failure, ok := errors.AsType[*Rejection](err); ok {
		return failure.Code
	}
	return "invalid_target"
}
