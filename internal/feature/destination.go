package feature

import (
	"xggit/internal/cmdexec"
)

// Destination describes the command published by a navigator result or
// a matching recent visit. Presentation choices are deliberately absent.
type Destination struct {
	cmdexec.Empty
	Worktree   string  `json:"worktree,omitempty"`
	Repository string  `json:"repository,omitempty"`
	Page       string  `json:"page,omitempty"`
	Target     string  `json:"target,omitempty"`
	Path       string  `json:"path,omitempty"`
	Revision   string  `json:"revision,omitempty"`
	Kind       string  `json:"kind,omitempty"`
	Query      *string `json:"query,omitempty"`
}
