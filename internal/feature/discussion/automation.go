package discussion

import (
	"encoding/json"

	"xggit/internal/collaboration"
	"xggit/internal/commandschema"
)

// Authorize checks remote command and arguments before opening the named
// space. Local draft and composite-item authority cannot cross this boundary.
func Authorize(store *collaboration.Store, command string, args []byte, grant string, lookup func(string, string) (string, bool)) (collaboration.Actor, bool, string) {
	if store == nil {
		return collaboration.Actor{}, false, "store_unavailable"
	}
	rule, ok := requests[command]
	if !ok || !rule.remote() {
		return collaboration.Actor{}, false, "command_not_allowed"
	}
	// The remote envelope cannot name a draft, a mark or pre-verified
	// content. Validate the same public shape before looking up an owner.
	limit := 0
	if rule.access != readPublished {
		limit = writeLimit
	}
	fields, err := commandschema.EnvelopeFields(args, rule.parameters, limit)
	if err != nil {
		return collaboration.Actor{}, false, "invalid_arguments"
	}
	var repo, page string
	_ = json.Unmarshal(fields["repository"], &repo)
	if v := fields["page"]; v != nil {
		_ = json.Unmarshal(v, &page)
	}
	space, ok := lookup(repo, page)
	if !ok {
		return collaboration.Actor{}, false, "unknown_repository"
	}
	actor, status, err := store.Authenticate(space, grant)
	if err != nil {
		return collaboration.Actor{}, false, "collaboration_unauthorized"
	}

	return actor, status, ""
}
