package app

import (
	"bytes"
	"encoding/json"
	"strings"
	"xggit/internal/address"
	"xggit/internal/automation"
)

// Describe supported operations on this exact URI. Admission still checks the
// current window, repository, document and optional tokens at execution time.
func describeResponse(r automation.ObjectRequest, t address.Address, response automation.Response) automation.Response {
	if r.Action != "inspect" || response.Error != nil {
		return response
	}
	d := json.NewDecoder(bytes.NewReader(response.Data))
	d.UseNumber()
	var out objectData
	if d.Decode(&out) != nil || out == nil {
		return automationError("invalid_response")
	}
	actions := []string{"inspect", "read"}
	links, _ := out["relations"].(map[string]any)
	if links == nil {
		links = map[string]any{}
	}
	kind, path, _ := strings.Cut(t.Path, "/")
	switch t.Space {
	case "app":
		links["info"] = "xggit://app/info"
		links["repositories"] = "xggit://app/repositories"
		links["current"] = "xggit://ui/current"
	case "ui":
		if current, ok := out["actions"].(map[string]any); ok {
			out["viewActions"] = current
		}
		if kind == "tabs" && path != "" && !strings.Contains(path, "/") || t.Path == "history" || t.Path == "history/latest" {
			actions = append(actions, "open")
		}
		if t.Path == "history/latest" {
			out["address"] = t.String()
			delete(out, "nextCursor")
			out["complete"] = true
			delete(out, "total")
			if items, ok := out["items"].([]any); ok && len(items) > 0 {
				if first, ok := items[0].(map[string]any); ok {
					links["commit"] = first["address"]
				}
			}
		}
		if regions, ok := out["regions"].(map[string]any); ok {
			for key, addr := range regions {
				links[key] = addr
			}
			if viewer, ok := regions["viewer"].(string); ok {
				if v, err := address.Parse(viewer); err == nil {
					links["visible"] = v.Child(v.Path + "/visible").String()
					links["textSelection"] = v.Child(v.Path + "/selection").String()
				}
			}
		}
		links["current"] = t.Child("current").String()
		discussion := t.Child("todos")
		discussion.Space = "collab"
		links["todos"] = discussion.String()
	case "git":
		actions = append(actions, "resolve")
		switch kind {
		case "commit":
			actions = append(actions, "open")
		case "blame":
			if t.Start == 0 {
				actions = append(actions, "open")
			}
		case "blob", "diff":
			if kind == "diff" && path == "" && out["scope"] == nil || out["source"] != nil {
				actions = append(actions, "open")
				if t.Start > 0 && out["sourceRef"] != nil {
					actions = append(actions, "mark")
				}
			}
		}
		links["repository"] = t.Child("info").String()
		if kind == "blob" || kind == "blame" {
			if oid := t.Get("rev"); oid != "" {
				links["commit"] = t.Child("commit/" + oid).String()
			}
		}
	case "collab":
		if kind == "todo" || kind == "thread" || kind == "todos" || kind == "threads" {
			actions = append(actions, "open")
		}
		for _, name := range []string{"todos", "threads"} {
			list := t.Child(name)
			if addr, ok := out["address"].(string); ok {
				if pinned, err := address.Parse(addr); err == nil {
					list = pinned
					list.Path = name
				}
			}
			links[name] = list.String()
		}
	}
	if out["address"] == nil {
		out["address"] = t.String()
	}
	out["actions"], out["relations"] = actions, links
	return objectOK(out)
}
