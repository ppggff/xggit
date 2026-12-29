package discussion

import (
	"testing"

	"xggit/internal/collaboration"
)

func TestRemoteAuthorityStaysBoundToCatalogAndCommand(t *testing.T) {
	h := storeHost(t)
	store := h.access.Store
	lookup := func(repo, page string) (string, bool) { return "s", repo == "alias" && page == "p" }
	args := []byte(`{"repository":"alias","page":"p"}`)
	if _, _, code := Authorize(nil, "todo.list", args, "", nil); code != "store_unavailable" {
		t.Fatal(code)
	}
	for _, v := range []struct{ id, body, want string }{
		{"thread.delete", "{}", "command_not_allowed"}, {"collaboration.draft", "{}", "command_not_allowed"},
		{"todo.get", "{}{}", "invalid_arguments"}, {"todo.get", "{\"arbitrary\":1}", "invalid_arguments"},
		{"todo.update", "{\"draftId\":\"local\"}", "invalid_arguments"},
		{"thread.get", "{}", "unknown_repository"}, {"todo.list", string(args), "collaboration_unauthorized"},
	} {
		if _, _, code := Authorize(store, v.id, []byte(v.body), "", lookup); code != v.want {
			t.Fatal(v, code)
		}
	}
	issued := resolve(t, h, "collaboration.grant", collaboration.Request{Title: "client", StatusWrite: true})
	commitChange(t, issued)
	if actor, _, code := Authorize(store, "todo.list", args, issued.secret, lookup); code != "" || actor.ID != issued.result.ID {
		t.Fatal(actor.ID, code)
	}
}
