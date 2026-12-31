package discussion

import (
	"bytes"
	"encoding/json"
	"testing"

	"xggit/internal/collaboration"
)

// Simulate the wire round-trip between authorization and preparation.
// Neither a new request nor another command may borrow the source.
func TestPublicationOnlyReattachesVerifiedEvidenceToItsOwnRequest(t *testing.T) {
	actor := collaboration.Actor{ClientID: "client", PublicNumber: 42}
	item := collaboration.TodoItem{Kind: "git", Note: "visible", SourceMark: 17, ProposedBy: actor,
		Source: collaboration.TodoSource{Path: "internal-path", Start: 1}, Excerpt: "private"}
	command := collaboration.Request{Repository: "repo", Title: "title", RequestID: "new",
		ItemChanges:     []collaboration.TodoItemChange{{Action: "add", Item: item}},
		CLICompositeKey: "private-key"}
	caller, raw, err := PublicationRequest(actor, "todo.create", command)
	if err != nil || caller.Actor == nil || *caller.Actor != actor || caller.StatusAllowed {
		t.Fatal(err, caller)
	}
	for _, field := range []string{"internal-path", "private", "source", "proposedBy", "cliCompositeKey", "client"} {
		if bytes.Contains(raw, []byte(field)) {
			t.Fatalf("authority exposed in public argument %q", field)
		}
	}
	var decoded collaboration.Request
	if err := json.Unmarshal(raw, &decoded); err != nil || len(decoded.ItemChanges) != 1 || decoded.ItemChanges[0].Item.Note != "visible" {
		t.Fatal(err, decoded)
	}
	command.ItemChanges[0].Item.Source.Path = "later"
	restored, err := caller.publication.restore("todo.create", decoded)
	if err != nil || restored.ItemChanges[0].Item != item || restored.CLICompositeKey != "private-key" {
		t.Fatal(err, restored)
	}
	if _, err := caller.publication.restore("todo.update", decoded); err == nil {
		t.Fatal("reused for a different action")
	}
	h := storeHost(t)
	h.access.Caller = caller
	for _, edit := range []func(*collaboration.Request){
		func(v *collaboration.Request) { v.Repository = "other" },
		func(v *collaboration.Request) { v.RequestID = "other" },
		func(v *collaboration.Request) { v.ItemChanges = nil },
		func(v *collaboration.Request) { v.ItemChanges[0].Item.Note = "edited" },
	} {
		changed := decoded
		edit(&changed)
		rejected(t, h, "todo.create", changed, "不符")
	}
}
