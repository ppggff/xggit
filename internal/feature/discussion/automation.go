package discussion

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"

	"xggit/internal/collaboration"
)

// Authorize checks remote command and arguments before opening the named
// space. Local draft and composite-item authority cannot cross this boundary.
func Authorize(store *collaboration.Store, command string, args []byte, grant string, lookup func(string, string) (string, bool)) (collaboration.Actor, bool, string) {
	if store == nil {
		return collaboration.Actor{}, false, "store_unavailable"
	}
	allowed := command == "todo.list" || command == "todo.get" || command == "thread.list" || command == "thread.get"
	for _, id := range writeIDs {
		if id == command && !strings.HasPrefix(id, "collaboration.") && id != "thread.delete" {
			allowed = true
		}
	}
	if !allowed {
		return collaboration.Actor{}, false, "command_not_allowed"
	}
	var r collaboration.Request
	dec := json.NewDecoder(bytes.NewReader(args))
	dec.DisallowUnknownFields()
	if dec.Decode(&r) != nil || dec.Decode(new(any)) != io.EOF || r.DraftID != "" ||
		r.MarkNumber != 0 || len(r.ItemChanges) != 0 || r.TodoType != "" || r.CLICompositeKey != "" {
		return collaboration.Actor{}, false, "invalid_arguments"
	}
	space, ok := lookup(r.Repository, r.Page)
	if !ok {
		return collaboration.Actor{}, false, "unknown_repository"
	}
	actor, status, err := store.Authenticate(space, grant)
	if err != nil {
		return collaboration.Actor{}, false, "collaboration_unauthorized"
	}

	return actor, status, ""
}
