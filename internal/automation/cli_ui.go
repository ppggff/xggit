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
		len(r.Include) > 6 || len(r.Items) > MaxUIMarkItems {
		return r, bad
	}
	for _, kind := range r.Include {
		if !slices.Contains([]string{"targets", "panels", "focus", "actions", "jobs", "find"}, kind) {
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
		valid = !state && !marks && !show && (req.Local || r.View != "") && validUIFind(r.Find)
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
	waitable := req.Method == "cli.ui.show" || req.Method == "cli.ui.result" || req.Method == "cli.ui.state"
	if !valid || req.WaitMillis != 0 && !waitable {
		return r, bad
	}
	return r, nil
}

func validUIFind(r *UIFindRequest) bool {
	if r == nil {
		return false
	}
	switch r.Action {
	case "set":
		return r.Mode == "" && r.Query != nil && len(*r.Query) <= 2048 && !strings.ContainsAny(*r.Query, "\r\n\x00")
	case "mode":
		return r.Query == nil && (r.Mode == "filter" || r.Mode == "locate")
	case "next", "previous":
		return r.Query == nil && r.Mode == ""
	}
	return false
}
