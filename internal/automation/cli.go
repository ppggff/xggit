package automation

import (
	"context"
	"encoding/hex"
	"errors"
	"os"
	"strings"
	"time"
)

const CLIProtocol = 3

func validHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil && strings.ToLower(value) == value
}

func ValidInstance(value string) bool {
	return len(value) == 36 && value[8] == '-' && value[13] == '-' && value[18] == '-' && value[23] == '-' &&
		value[14] == '4' && strings.ContainsRune("89ab", rune(value[19])) && validHex(strings.ReplaceAll(value, "-", ""), 32)
}

func validateCLI(r Request) error {
	bad := errors.New("invalid_arguments")
	if r.Protocol <= 0 || !ValidInstance(r.Instance) || r.Run == "" || len(r.Run) > 80 ||
		r.Command != "" || r.Repository != "" || r.Page != "" || r.Kind != "" || r.Revision != "" ||
		r.StartLine != 0 || r.LineCount != 0 || r.RequestID != "" || r.Query != "" || r.After != "" ||
		r.Grant != "" && !validHex(r.Grant, 64) || r.Author != "" && !validHex(r.Author, 64) || len(r.Name) > 128 {
		return bad
	}
	if r.Local {
		if r.Grant != "" || r.Author != "" || r.AuthorHash != "" || r.Name != "" {
			return bad
		}
		if r.Method == "cli.feedback" && r.WaitMillis == 0 && len(r.Arguments) > 0 && len(r.Arguments) <= 8192 {
			return nil
		}
		if r.Method == "cli.usage" && len(r.Arguments) > 0 && len(r.Arguments) <= 512 && r.WaitMillis == 0 {
			return nil
		}
		if r.Method == "cli.object" {
			_, _, err := DecodeObject(r.Arguments)
			return err
		}
		if r.Method == "cli.git.read" {
			_, err := DecodeGitRequest(r)
			return err
		}
		if strings.HasPrefix(r.Method, "cli.ui.") {
			_, err := DecodeUIRequest(r)
			return err
		}
		if strings.HasPrefix(r.Method, "cli.todo.") {
			_, err := DecodeTodoRequest(r)
			return err
		}
		return bad
	}
	if r.Method == "cli.git.read" {
		if r.Grant == "" || r.AuthorHash != "" || r.Name != "" {
			return bad
		}
		_, err := DecodeGitRequest(r)
		return err
	}
	if strings.HasPrefix(r.Method, "cli.ui.") {
		if r.Grant == "" || r.AuthorHash != "" || r.Name != "" {
			return bad
		}
		_, err := DecodeUIRequest(r)
		return err
	}
	if strings.HasPrefix(r.Method, "cli.todo.") {
		if r.Grant == "" || r.AuthorHash != "" || r.Name != "" {
			return bad
		}
		_, err := DecodeTodoRequest(r)
		return err
	}
	if len(r.Arguments) != 0 || r.WaitMillis != 0 {
		return bad
	}
	switch r.Method {
	case "cli.status":
		if r.AuthorHash == "" && r.Name == "" && (r.Author == "" || r.Grant != "") {
			return nil
		}
	case "cli.ai.register":
		if r.Grant != "" && r.Author == "" && validHex(r.AuthorHash, 64) {
			return nil
		}
	case "cli.ai.rename":
		if r.Grant != "" && r.Author != "" && r.AuthorHash == "" {
			return nil
		}
	}
	return bad
}

func StartCLI(stateDir, instance, run string, query Query) (*Server, error) {
	if !ValidInstance(instance) || run == "" || len(run) > 80 {
		return nil, errors.New("invalid xggit instance or run")
	}
	return start(stateDir, Discovery{Version: CLIProtocol, Instance: instance, Run: run}, query)
}

// CallCLI re-discovers the endpoint and checks the pinned instance on every invocation.
func CallCLI(ctx context.Context, stateDir, instance string, req Request) (Response, error) {
	d, err := ReadDiscoveryFile(DiscoveryPath(stateDir))
	if errors.Is(err, os.ErrNotExist) {
		return Response{}, &Error{Code: "app_unavailable", Message: "xggit is stopped or its local connection is disabled"}
	}
	if err != nil {
		return Response{}, &Error{Code: "discovery_invalid", Message: "xggit local connection information is invalid"}
	}
	if d.Version != CLIProtocol {
		return Response{}, &Error{Code: "version_mismatch", Message: "xggit and xggitctl use different connection protocols"}
	}
	if instance != d.Instance {
		return Response{}, &Error{Code: "instance_mismatch", Message: "this state directory belongs to a different xggit instance"}
	}
	req.Protocol, req.Instance, req.Run = CLIProtocol, d.Instance, d.Run
	if err := validateCLI(req); err != nil {
		return Response{}, &Error{Code: "invalid_arguments", Message: "invalid CLI connection arguments"}
	}
	resp, err := call(ctx, d, req)
	// Only retry a refused read against this exact endpoint and run.
	// Never replay commands, or retry an ambiguous transport failure.
	if req.Local && req.Method == "cli.object" && busyRefusal(resp, err) {
		obj, _, decodeErr := DecodeObject(req.Arguments)
		if decodeErr == nil && obj.Action == "read" {
			for _, delay := range []time.Duration{100 * time.Millisecond, 200 * time.Millisecond, 400 * time.Millisecond} {
				select {
				case <-ctx.Done():
					return Response{}, ctx.Err()
				case <-time.After(delay):
				}
				resp, err = call(ctx, d, req)
				if !busyRefusal(resp, err) {
					break
				}
			}
		}
	}
	return resp, err
}

func busyRefusal(resp Response, err error) bool {
	var e *Error
	return resp.Error == nil && errors.As(err, &e) && e.Code == "server_busy"
}
