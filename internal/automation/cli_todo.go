package automation

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf8"
)

// A 32 KiB body can occupy six times that size after JSON escaping.
const MaxCLITodoArguments = 208 << 10

type TodoRequest struct {
	Repository string            `json:"repository,omitempty"`
	Target     string            `json:"target,omitempty"`
	Kind       string            `json:"kind,omitempty"`
	Status     string            `json:"status,omitempty"`
	Query      string            `json:"query,omitempty"`
	Cursor     string            `json:"cursor,omitempty"`
	Limit      int               `json:"limit,omitempty"`
	Since      *uint64           `json:"since,omitempty"`
	Source     bool              `json:"source,omitempty"`
	Around     *int              `json:"around,omitempty"`
	MentionsMe bool              `json:"mentionsMe,omitempty"`
	Parent     string            `json:"parent,omitempty"`
	AtRef      string            `json:"atRef,omitempty"`
	Title      string            `json:"title,omitempty"`
	Body       string            `json:"body,omitempty"`
	Mentions   []uint64          `json:"mentions,omitempty"`
	RequestKey string            `json:"requestKey,omitempty"`
	Revision   uint64            `json:"revision,omitempty"`
	Item       string            `json:"item,omitempty"`
	Items      []TodoItemRequest `json:"items,omitempty"`
}

type TodoItemRequest struct {
	Action   string  `json:"action"`
	Ref      string  `json:"ref"`
	Note     *string `json:"note,omitempty"`
	Position int     `json:"position,omitempty"`
	Excerpt  bool    `json:"excerpt,omitempty"`
}

func DecodeTodoRequest(req Request) (TodoRequest, error) {
	var r TodoRequest
	bad := errors.New("invalid_arguments")
	if len(req.Arguments) == 0 || len(req.Arguments) > MaxCLITodoArguments || !utf8.Valid(req.Arguments) ||
		!bytes.HasPrefix(bytes.TrimSpace(req.Arguments), []byte("{")) || req.WaitMillis < 0 || req.WaitMillis > 15000 {
		return r, bad
	}
	dec := json.NewDecoder(bytes.NewReader(req.Arguments))
	dec.DisallowUnknownFields()
	if dec.Decode(&r) != nil || dec.Decode(new(any)) != io.EOF || len(r.Repository) > 128 || len(r.Target) > 256 || len(r.Parent) > 256 ||
		len(r.AtRef) > 320 || len(r.Query) > 256 || len(r.Cursor) > 128 || len(r.Body) > 32768 || len(r.Title) > 512 ||
		len(r.Mentions) > 16 || r.Limit < 0 || r.Limit > 20 || len(r.RequestKey) > 128 ||
		len(r.Item) > 256 || len(r.Items) > 24 {
		return r, bad
	}
	for _, item := range r.Items {
		if item.Ref == "" || len(item.Ref) > 320 || item.Note != nil && (len(*item.Note) > 512 || strings.ContainsRune(*item.Note, 0)) {
			return r, bad
		}
		switch item.Action {
		case "add":
			if item.Position != 0 {
				return r, bad
			}
		case "move":
			if item.Excerpt || item.Note != nil || item.Position < 1 || item.Position > 24 {
				return r, bad
			}
		case "remove", "note":
			if item.Excerpt || item.Position != 0 || (item.Action == "note") != (item.Note != nil) {
				return r, bad
			}
		default:
			return r, bad
		}
	}
	read := r.RequestKey == "" && r.Parent == "" && r.AtRef == "" && r.Title == "" && r.Body == "" && len(r.Mentions) == 0 && r.Revision == 0
	write := r.RequestKey != "" && strings.TrimSpace(r.RequestKey) == r.RequestKey && !strings.ContainsAny(r.RequestKey, "\r\n\x00") &&
		r.Status == "" && r.Query == "" && r.Cursor == "" && r.Limit == 0 && r.Since == nil && !r.MentionsMe && !r.WantsSource() && req.WaitMillis == 0
	switch req.Method {
	case "cli.todo.list":
		if read && r.Target == "" && r.Item == "" && len(r.Items) == 0 && !r.WantsSource() && r.Since == nil && req.WaitMillis == 0 {
			return r, nil
		}
	case "cli.todo.show":
		if read && r.Target != "" && len(r.Items) == 0 && r.Kind == "" && r.Status == "" && r.Query == "" && !r.MentionsMe &&
			(req.WaitMillis == 0 || r.Since != nil && r.Cursor == "" && !r.WantsSource()) &&
			(r.Around == nil || *r.Around >= 0 && *r.Around <= CLISourceLines/2) {
			return r, nil
		}
	case "cli.todo.create":
		if write && r.Target == "" && r.Parent == "" && r.Revision == 0 && r.Item == "" &&
			(len(r.Items) == 0 || r.AtRef == "" && r.Kind == "composite") {
			for _, item := range r.Items {
				if item.Action != "add" {
					return r, bad
				}
			}
			return r, nil
		}
	case "cli.todo.update":
		if write && r.Target != "" && r.Parent == "" && r.Kind == "" && r.AtRef == "" && r.Item == "" &&
			r.Revision != 0 && len(r.Items) != 0 && r.Title == "" && r.Body == "" && len(r.Mentions) == 0 {
			return r, nil
		}
	case "cli.todo.reply":
		if write && r.Target != "" && r.Kind == "" && r.Title == "" && r.AtRef == "" && r.Item == "" && len(r.Items) == 0 && strings.TrimSpace(r.Body) != "" {
			return r, nil
		}
	}
	return r, bad
}

func (r TodoRequest) WantsSource() bool { return r.Source || r.Around != nil }

func (r TodoRequest) WantsExcerpt() bool {
	for _, item := range r.Items {
		if item.Excerpt {
			return true
		}
	}
	return false
}
