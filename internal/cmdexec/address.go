package cmdexec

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
