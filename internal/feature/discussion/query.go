package discussion

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
)

// Observation carries a detached, bounded read, never a handle to the
// store, an editor or the host. An external reader cannot see Todo items.
type Observation struct {
	State           collaboration.State
	Space           string
	Ready, External bool
}

func (v Observation) Answer(id string, r collaboration.Request) (any, *cmdkernel.Error) {
	if !v.Ready {
		return nil, &cmdkernel.Error{Code: "invalid_target", Message: "仓库或协作存储不可用"}
	}
	state := v.State
	r.Repository = v.Space
	if id == "todo.get" && v.External {
		if t, ok := state.Todos[r.Target]; ok {
			t.Items = nil
			state.Todos = map[string]collaboration.Todo{r.Target: t}
		}
	}
	value, e := Query(state, id, r)
	if e != nil {
		return nil, &cmdkernel.Error{Code: "not_found", Message: e.Error()}
	}
	return value, nil
}
func Query(state collaboration.State, id string, r collaboration.Request) (any, error) {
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

func Summary(store *collaboration.Store, failure string) map[string]any {
	out := map[string]any{"available": store != nil, "error": failure, "externalWriteDefault": false}
	if store != nil {
		revision, todos, threads, drafts := store.Summary()
		instance, err := store.PublicIdentity()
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

// Observe bounds object lookups to the requested context. Collection queries
// require public numbers assigned over the full snapshot.
func Observe(store *collaboration.Store, space string, external bool, id, target string) Observation {
	out := Observation{Ready: true, Space: space, External: external}
	if id == "todo.get" || id == "thread.get" {
		out.State = store.ObjectContext(space, id, target)
	} else {
		out.State = store.NumberedSnapshot()
	}
	return out
}
