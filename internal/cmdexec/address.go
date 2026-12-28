package cmdexec

import (
	"xggit/internal/cmdkernel"
)

// Address identifies the owner of a repository or page command. Empty
// fields keep their previous meaning for each command (e.g. the foreground).
type Address struct {
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
}

// Scoped binds a fresh copy of a control's input to its original owner.
// It never changes an input retained by a rendered frame.
type Scoped interface {
	Payload
	WithOwner(Address) Payload
}

// ReaderFieldKey is the saved input identity shared by every reader mount.
// Only page fields use a native page prefix and a code or diff region.
func ReaderFieldKey(scope, repository, page, source, side, kind string) string {
	key := cmdkernel.Key(struct{ Scope, Repository, Page, Source, Side, Kind string }{scope, repository, page, source, side, kind})
	if scope == "page" {
		region := "code"
		if side == "old" || side == "new" {
			region = "diff"
		}
		return "page/" + page + "/reader/" + key + "/" + region
	}
	return "reader/" + key
}
