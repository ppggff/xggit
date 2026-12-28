package cli

import (
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/filebodyview"
)

type ObjectInput struct {
	cmdexec.Empty
	Commits    []string `json:"commits,omitempty"`
	Cursor     string   `json:"cursor,omitempty"`
	Mode       string   `json:"mode,omitempty"`
	Repository string   `json:"repository,omitempty"`
	Page       string   `json:"page,omitempty"`
	Target     string   `json:"target,omitempty"`
	Path       string   `json:"path,omitempty"`
	Revision   string   `json:"revision,omitempty"`
}

type SubmitObject func(id string, args ObjectInput, uri string) automation.Response

func SelectionToken(scene, document string, r filebodyview.Reading) string {
	return cmdkernel.Key([]any{scene, document, r.Code.Selections, r.Diff.Selected, r.Diff.HasSelection, r.Diff.Sides[0].Selections, r.Diff.Sides[1].Selections})
}
func CheckObjectView(r automation.ObjectRequest, modal, active bool, view, selection func() string) *automation.Response {
	fail := func(code string) *automation.Response { x := Error(code); return &x }
	if modal {
		return fail("modal_open")
	}
	if !active {
		return fail("no_active_repo")
	}
	if r.View != "" && view() != r.View {
		return fail("view_changed")
	}
	if r.Selection != "" && selection() != r.Selection {
		return fail("selection_changed")
	}
	return nil
}
