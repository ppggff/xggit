package discussion

import (
	"fmt"
	"slices"
	"strings"
	"xggit/internal/collaboration"
)

func DraftRequest(state collaboration.State, space, pageID, editing string) (collaboration.Request, string, error) {
	r := collaboration.Request{Repository: space, Page: pageID, DraftID: pageID + "/" + editing, Kind: editing}
	parts := strings.SplitN(editing, ":", 3)
	if len(parts) < 2 {
		return r, "", fmt.Errorf("草稿目标无效")
	}
	id := parts[1]
	cmd := ""
	switch parts[0] {
	case "anchor":
		anchor, err := ParseAnchor(editing)
		if err != nil {
			return r, "", fmt.Errorf("评论锚点无效")
		}
		r.Anchor, r.Kind, r.OID = anchor, anchor.Kind, anchor.OID
		cmd = "thread.create"
	case "todo":
		if id == "new" || id == "new-composite" {
			cmd = "todo.create"
			if id == "new-composite" {
				r.TodoType = collaboration.TodoComposite
			}
		} else {
			t, ok := state.Todos[id]
			if !ok || t.Space != space {
				return r, "", fmt.Errorf("事项不可用")
			}
			cmd = "todo.update"
			r.Target = id
			r.Title = t.Title
			r.Body = t.Body
			r.ExpectedRevision = t.Revision
		}
	case "item-note":
		t := state.Todos[id]
		if t.ID == "" || t.Space != space || len(parts) != 3 {
			return r, "", fmt.Errorf("引用所属事项不可用")
		}
		index := slices.IndexFunc(t.Items, func(item collaboration.TodoItem) bool { return item.ID == parts[2] })
		if index < 0 {
			return r, "", fmt.Errorf("引用条目不可用")
		}
		cmd = "todo.update"
		r.Target, r.Body, r.ExpectedRevision = id, t.Items[index].Note, t.Revision
	case "reply-to":
		co, ok := state.Comments[id]
		if !ok || state.Threads[co.Thread].Space != space {
			return r, "", fmt.Errorf("父评论不可用")
		}
		r.Target, r.Parent = co.Thread, co.ID
		r.ExpectedRevision = state.Threads[co.Thread].Revision
		cmd = "comment.reply"
	case "reply", "convert":
		t, ok := state.Threads[id]
		if !ok || t.Space != space {
			return r, "", fmt.Errorf("讨论不可用")
		}
		r.Target = id
		r.ExpectedRevision = t.Revision
		cmd = "comment.reply"
		if parts[0] == "convert" {
			cmd = "todo.create-from-thread"
			r.Title = "跟进讨论"
			for _, co := range state.Comments {
				if co.Thread == id && !co.Retracted {
					r.Body = co.Body
					break
				}
			}
		}
	case "comment":
		co, ok := state.Comments[id]
		if !ok || state.Threads[co.Thread].Space != space {
			return r, "", fmt.Errorf("评论不可用")
		}
		r.Target = id
		r.Body = co.Body
		r.ExpectedRevision = co.Revision
		cmd = "comment.edit"
	case "thread":
		if len(parts) != 3 {
			return r, "", fmt.Errorf("讨论锚点缺失")
		}
		cmd = "thread.create"
		r.Kind = id
		r.Target = parts[2]
		if id == "commit" {
			r.OID = parts[2]
		}
	default:
		return r, "", fmt.Errorf("草稿类型无效")
	}
	if d, ok := state.Drafts[r.DraftID]; ok {
		r.Anchor = d.Anchor
		r.Title = d.Title
		r.Body = d.Body
		r.ExpectedRevision = d.BaseRevision
	}
	return r, cmd, nil
}
