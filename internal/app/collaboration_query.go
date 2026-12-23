package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"xggit/internal/automation"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
)

func collaborationQuery(state collaboration.State, id string, r collaboration.Request) (any, error) {
	limit := int(min(r.Limit, 20))
	if limit == 0 {
		limit = 10
	}
	if id == "todo.list" && r.Kind != "" {
		entries := collaboration.FilterEntries(collaboration.Entries(state, r.Repository), r.Title, r.Status, r.Kind)
		items := []collaboration.Entry{}
		next := ""
		// Cursor uses deterministic IDs, independent of edits and update ordering.
		sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
		for _, entry := range entries {
			if entry.ID <= r.Cursor {
				continue
			}
			if len(items) >= limit {
				next = items[len(items)-1].ID
				break
			}
			entry.Anchor.Patch = ""
			entry.Body = ""
			items = append(items, entry)
		}
		return map[string]any{"revision": state.Revision, "items": items, "nextCursor": next}, nil
	}
	isTodo := strings.HasPrefix(id, "todo.")
	get := strings.HasSuffix(id, ".get")
	if get {
		if isTodo {
			t, ok := state.Todos[r.Target]
			if !ok || t.Space != r.Repository {
				return nil, fmt.Errorf("事项不存在")
			}
			t.Anchor.Patch = ""
			return map[string]any{"revision": state.Revision, "todo": t}, nil
		}
		th, ok := state.Threads[r.Target]
		if !ok || th.Space != r.Repository {
			return nil, fmt.Errorf("讨论不存在")
		}
		th.Anchor.Patch = ""
		th.Root = collaboration.RootComment(state, th.ID)
		ids := []string{}
		for key, c := range state.Comments {
			if c.Thread == th.ID && key > r.Cursor {
				ids = append(ids, key)
			}
		}
		sort.Strings(ids)
		cs := []collaboration.Comment{}
		next := ""
		size := 0
		for _, key := range ids {
			c := state.Comments[key]
			if c.Parent == "" && c.ID != th.Root {
				c.Parent = th.Root
			}
			c.History = nil
			if c.Retracted {
				c.Body = ""
			}
			encoded, _ := json.Marshal(c)
			if len(cs) >= limit || len(cs) > 0 && size+len(encoded) > 192<<10 {
				next = cs[len(cs)-1].ID
				break
			}
			size += len(encoded)
			cs = append(cs, c)
		}
		return map[string]any{"revision": state.Revision, "thread": th, "comments": cs, "nextCursor": next}, nil
	}
	ids := []string{}
	if isTodo {
		for key, t := range state.Todos {
			if t.Space == r.Repository && (r.Status == "" || t.Status == r.Status) && key > r.Cursor {
				ids = append(ids, key)
			}
		}
	} else {
		for key, t := range state.Threads {
			if t.Space == r.Repository && (r.OID == "" || t.Anchor.OID == r.OID) && key > r.Cursor {
				ids = append(ids, key)
			}
		}
	}
	sort.Strings(ids)
	rows := []any{}
	next := ""
	for i, key := range ids {
		if i >= limit {
			next = ids[i-1]
			break
		}
		if isTodo {
			t := state.Todos[key]
			t.Body = ""
			t.Anchor.Patch = ""
			t.Items = nil
			rows = append(rows, t)
		} else {
			th := state.Threads[key]
			th.Anchor.Patch = ""
			th.Root = collaboration.RootComment(state, th.ID)
			rows = append(rows, th)
		}
	}
	return map[string]any{"revision": state.Revision, "items": rows, "nextCursor": next}, nil
}
func (a *App) executeCollaborationAutomation(req automation.Request) automation.Response {
	if req.Run != a.commandRun() {
		return automationError("stale_run")
	}
	if a.collaboration.store == nil {
		return automationError("store_unavailable")
	}
	allowed := req.Command == "todo.list" || req.Command == "todo.get" || req.Command == "thread.list" || req.Command == "thread.get"
	for _, id := range collaborationWriteIDs() {
		if id == req.Command && !strings.HasPrefix(id, "collaboration.") && id != "thread.delete" {
			allowed = true
		}
	}
	if !allowed {
		return automationError("command_not_allowed")
	}
	var r collaboration.Request
	dec := json.NewDecoder(bytes.NewReader(req.Arguments))
	dec.DisallowUnknownFields()
	if dec.Decode(&r) != nil || dec.Decode(new(any)) != io.EOF || r.DraftID != "" ||
		r.MarkNumber != 0 || len(r.ItemChanges) != 0 || r.TodoType != "" || r.CLICompositeKey != "" {
		return automationError("invalid_arguments")
	}
	s, _, err := a.collaborationOwner(r.Repository, r.Page)
	if err != nil {
		return automationError("unknown_repository")
	}
	actor, status, err := a.collaboration.store.Authenticate(a.collaborationSpace(s), req.Grant)
	if err != nil {
		return automationError("collaboration_unauthorized")
	}
	a.collaboration.actor = &actor
	a.collaboration.statusAllowed = status
	defer func() { a.collaboration.actor = nil; a.collaboration.statusAllowed = false }()
	result := a.invokeRawCommand(req.Command, "automation", req.Arguments)
	if result.Error != nil {
		return automation.Response{Error: &automation.Error{Code: result.Error.Code, Message: result.Error.Message}}
	}
	return automationResponse(map[string]any{"data": result.Data, "status": result.Status, "requestId": result.RequestID, "commandId": result.CommandID}, true)
}

func (a *App) collaborationUIState() map[string]any {
	out := map[string]any{"available": a.collaboration.store != nil, "error": a.collaboration.err, "externalWriteDefault": false}
	if a.collaboration.store != nil {
		revision, todos, threads, drafts := a.collaboration.store.Summary()
		instance, err := a.collaboration.store.PublicIdentity()
		out["instanceId"] = instance
		out["publicNumbersAvailable"] = err == nil
		if err != nil {
			out["publicNumberError"] = err.Error()
		}
		out["revision"] = revision
		out["todoCount"] = todos
		out["threadCount"] = threads
		out["draftCount"] = drafts
	}
	return out
}

func (a *App) queryCollaborationCommand(id string, raw json.RawMessage) (any, *cmdkernel.Error) {
	var r collaboration.Request
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&r) != nil {
		return nil, &cmdkernel.Error{Code: "invalid_arguments", Message: "无效查询参数"}
	}
	s, _, err := a.collaborationOwner(r.Repository, r.Page)
	if err != nil || a.collaboration.store == nil {
		return nil, &cmdkernel.Error{Code: "invalid_target", Message: "仓库或协作存储不可用"}
	}
	r.Repository = a.collaborationSpace(s)
	var state collaboration.State
	if id == "todo.get" || id == "thread.get" {
		state = a.collaboration.store.ObjectContext(r.Repository, id, r.Target)
		if id == "todo.get" && a.collaboration.actor != nil {
			if t, ok := state.Todos[r.Target]; ok {
				t.Items = nil
				state.Todos[r.Target] = t
			}
		}
	} else {
		state = a.collaboration.store.NumberedSnapshot()
	}
	value, err := collaborationQuery(state, id, r)
	if err != nil {
		return nil, &cmdkernel.Error{Code: "not_found", Message: err.Error()}
	}
	return value, nil
}
