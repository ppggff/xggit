package app

import (
	"strings"
	"xggit/internal/collaboration"
)

// Admission reads only the records that a page operation or ordinary write
// needs. View operations which create/migrate drafts retain the full detached
// state until their existing multi-record preparation has completed.
func (a *App) collaborationReadContext(id string, r collaboration.Request, p *page) collaboration.State {
	store := a.collaboration.store
	if id == "collaboration.view" {
		switch r.Kind {
		case "split", "scroll", "filter", "tag", "expand", "toggle", "new", "close", "thread", "branch", "history-toggle", "history-cancel", "find-mode", "find-query", "find-move":
			return store.Context(nil, nil)
		case "select", "collapse", "history-thread", "history-confirm":
			return store.Context([]string{strings.TrimPrefix(r.Target, "thread:")}, nil)
		case "edit":
			if r.Target == "" || r.Target == "drafts" || r.Target == "grants" {
				return store.Context(nil, nil)
			}
			if strings.HasPrefix(r.Target, "convert:") {
				return store.Snapshot()
			}
			ids := []string{}
			if parts := strings.SplitN(r.Target, ":", 3); len(parts) > 1 {
				ids = append(ids, parts[1])
			}
			return store.Context(ids, []string{p.id + "/" + r.Target})
		}
		return store.Snapshot()
	}
	if id == "collaboration.grant" || id == "collaboration.revoke" || id == "thread.delete" || strings.HasSuffix(id, ".list") || strings.HasSuffix(id, ".get") {
		return store.Snapshot()
	}
	editing := strings.TrimPrefix(r.DraftID, p.id+"/")
	// Legacy convert editors derive a body from a thread's comments.
	if strings.HasPrefix(editing, "convert:") {
		return store.Snapshot()
	}
	ids := []string{r.Target, r.Parent}
	if parts := strings.SplitN(editing, ":", 3); len(parts) > 1 {
		ids = append(ids, parts[1])
	}
	return store.Context(ids, []string{r.DraftID})
}
