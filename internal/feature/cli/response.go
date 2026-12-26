package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"xggit/internal/automation"
	"xggit/internal/collaboration"
)

func Error(code string) automation.Response {
	return automation.Response{Error: &automation.Error{Code: code, Message: code}}
}

func Response(data any, ready bool) automation.Response {
	b, err := json.Marshal(data)
	if err != nil || len(b) > automation.MaxResponse-256 {
		return Error("projection_too_large")
	}
	sum := sha256.Sum256(b)
	return automation.Response{Data: b, Ready: ready, Key: hex.EncodeToString(sum[:])}
}

func Failure(code string, err error) automation.Response {
	return automation.Response{Error: &automation.Error{Code: code, Message: err.Error()}}
}

func AuthorError(err error) automation.Response {
	switch {
	case errors.Is(err, collaboration.ErrCLIClient), errors.Is(err, collaboration.ErrCLIAuthor):
		return Failure("permission_denied", err)
	case errors.Is(err, collaboration.ErrCLIName), errors.Is(err, collaboration.ErrCLIKey):
		return Failure("invalid_arguments", err)
	default:
		return Error("author_save_failed")
	}
}

func TodoError(code, message string) *automation.Error {
	return &automation.Error{Code: code, Message: message}
}

func TodoFailure(err error) automation.Response {
	var failure *automation.Error
	if errors.As(err, &failure) {
		return automation.Response{Error: failure}
	}
	return Failure("execution_failed", err)
}
