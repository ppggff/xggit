package automation

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"unicode/utf8"
)

const MaxUIMarkItems = 8

type UIMarkItem struct {
	Number uint64 `json:"number,omitempty"`
	At     string `json:"at"`
	Label  string `json:"label,omitempty"`
}

type UIFindRequest struct {
	Action string  `json:"action"`
	Scope  string  `json:"scope,omitempty"`
	Expr   *string `json:"expr,omitempty"`
	Target string  `json:"target,omitempty"`
	Join   string  `json:"join,omitempty"`
	Query  *string `json:"query,omitempty"`
	Mode   string  `json:"mode,omitempty"`
}

type UIRequest struct {
	Target    string         `json:"target,omitempty"`
	Page      string         `json:"page,omitempty"`
	Include   []string       `json:"include,omitempty"`
	View      string         `json:"view,omitempty"`
	Group     uint64         `json:"group,omitempty"`
	Revision  uint64         `json:"revision,omitempty"`
	Operation string         `json:"operation,omitempty"`
	Items     []UIMarkItem   `json:"items,omitempty"`
	Find      *UIFindRequest `json:"find,omitempty"`
}

func DecodeUIRequest(req Request) (UIRequest, error) {
	var r UIRequest
	bad := errors.New("invalid_arguments")
	if len(req.Arguments) > 16<<10 || !utf8.Valid(req.Arguments) ||
		!bytes.HasPrefix(bytes.TrimSpace(req.Arguments), []byte("{")) || req.WaitMillis < 0 || req.WaitMillis > 12000 {
		return r, bad
	}
	d := json.NewDecoder(bytes.NewReader(req.Arguments))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil || d.Decode(new(any)) != io.EOF || len(r.Target) > 320 ||
		len(r.Page) > 80 || len(r.Operation) > 80 || r.View != "" && !validHex(r.View, 64) ||
		len(r.Include) > 7 || len(r.Items) > MaxUIMarkItems {
		return r, bad
	}
	for _, kind := range r.Include {
		if !slices.Contains([]string{"targets", "panels", "focus", "actions", "jobs", "find", "search"}, kind) || kind == "search" && !req.Local {
			return r, bad
		}
	}
	for _, item := range r.Items {
		if item.At == "" || len(item.At) > 320 || len(item.Label) > 320 || strings.ContainsAny(item.Label, "\r\n\x00") {
			return r, bad
		}
	}
	state := r.Page != "" || len(r.Include) != 0
	marks := r.Group != 0 || r.Revision != 0 || len(r.Items) != 0
	show := r.Target != "" || r.Operation != ""
	valid := false
	switch req.Method {
	case "cli.ui.state":
		valid = !marks && !show && r.View == ""
	case "cli.ui.show":
		valid = !state && !marks && r.Target != "" && (req.Local || r.View != "") && r.Operation == ""
	case "cli.ui.result":
		valid = !state && !marks && r.Operation != "" && r.View == "" && r.Target == ""
	case "cli.ui.find":
		valid = !state && !marks && r.Target == "" && (r.Operation == "" || req.Local && validCallID(r.Operation)) && (req.Local || r.View != "") && validUIFind(r.Find, req.Local)
	case "cli.ui.find.result":
		valid = req.Local && !state && !marks && r.View == "" && r.Target == "" && validCallID(r.Operation)
	case "cli.ui.mark.set":
		valid = !state && !show && (req.Local || r.View != "") && len(r.Items) != 0 && (r.Group == 0) == (r.Revision == 0)
	case "cli.ui.mark.get":
		valid = !state && !show && r.View == "" && r.Group != 0 && r.Revision == 0 && len(r.Items) == 0
	case "cli.ui.mark.clear":
		valid = !state && !show && r.View == "" && r.Group != 0 && r.Revision != 0 && len(r.Items) == 0
	}
	if req.Method != "cli.ui.find" && r.Find != nil {
		return r, bad
	}
	waitable := req.Method == "cli.ui.find.result" || req.Method == "cli.ui.find" && req.Local && r.Find != nil && r.Find.Scope != "background" || req.Method == "cli.ui.show" || req.Method == "cli.ui.result" || req.Method == "cli.ui.state"
	if !valid || req.WaitMillis != 0 && !waitable {
		return r, bad
	}
	return r, nil
}

func validUIFind(r *UIFindRequest, local bool) bool {
	if r == nil || len(r.Target) > 64 || (r.Scope != "" && r.Scope != "filter" && r.Scope != "background") {
		return false
	}
	for _, v := range []*string{r.Query, r.Expr} {
		if v != nil && (len(*v) > 2048 || strings.ContainsAny(*v, "\r\n\x00")) {
			return false
		}
	}
	plain := r.Expr == nil && r.Join == "" && r.Target == ""
	if plain && r.Scope == "" {
		switch r.Action {
		case "set":
			return r.Mode == "" && r.Query != nil
		case "mode":
			return r.Query == nil && (r.Mode == "filter" || r.Mode == "locate")
		case "next", "previous":
			return r.Query == nil && r.Mode == ""
		}
	}
	if !local || r.Mode != "" || r.Query != nil || r.Expr != nil && strings.TrimSpace(*r.Expr) == "" {
		return false
	}
	if r.Scope == "background" {
		return plain && slices.Contains([]string{"pause", "resume", "retry", "hide"}, r.Action)
	}
	if r.Join != "" && r.Join != "and" && r.Join != "or" {
		return false
	}
	switch r.Action {
	case "set", "add":
		return r.Expr != nil && r.Target == "" && (r.Action == "add" || r.Join == "")
	case "replace":
		return r.Expr != nil && r.Target != "" && r.Join == ""
	case "join":
		return r.Expr == nil && r.Target != "" && r.Join != ""
	case "remove", "exclude", "group", "ungroup", "negate-group", "remove-group":
		return r.Expr == nil && r.Join == "" && r.Target != ""
	case "convert":
		return plain && r.Scope == ""
	case "clear", "retry", "cancel":
		return plain
	}
	return false
}
