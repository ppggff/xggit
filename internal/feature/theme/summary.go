package theme

import (
	"bytes"
	"encoding/json"

	"xggit/internal/colors"
	"xggit/internal/themeedit"
)

// Report is the editor in ui.state.
type Report struct {
	themeedit.State
	Dirty         bool             `json:"dirty"`
	Valid         bool             `json:"valid"`
	Roles         []themeedit.Role `json:"roles"`
	VisibleRoles  []string         `json:"visibleRoles"`
	ModifiedRoles []string         `json:"modifiedRoles"`
}

func (c *Engine) Report(h Host) Report {
	draft := themeedit.CloneState(c.State.editor)
	defaults, roles := colors.Defaults(draft.Draft.Base)
	if reason := c.refused(h); reason != "" {
		draft.Error = reason
	}
	v := Report{State: draft, Dirty: dirty(h, draft), Valid: savable(draft), Roles: roles, VisibleRoles: []string{}, ModifiedRoles: []string{}}
	for i, r := range roles {
		roles[i].Label = colors.RoleLabel(r.ID, h.Text)
		if themeedit.ColorsDiffer(draft.Draft.Colors[r.ID], defaults[r.ID]) {
			v.ModifiedRoles = append(v.ModifiedRoles, r.ID)
		}
	}
	for _, r := range c.visible(h) {
		v.VisibleRoles = append(v.VisibleRoles, r.ID)
	}
	return v
}

// dirty reports whether saving would change something.
func dirty(h Host, e themeedit.State) bool {
	saved, ok := Own(h.Settings().Own(), e.Draft.ID)
	if !ok {
		return true
	}
	before, _ := json.Marshal(colors.Complete(saved))
	after, _ := json.Marshal(e.Draft)
	return !bytes.Equal(before, after) || e.Hex != e.Draft.Colors[e.Role]
}

func savable(e themeedit.State) bool {
	return validate(e.Draft) == nil && themeedit.ValidateColor(e.Hex) == nil
}

// refused is why the last control did nothing, while its draft is still shown.
func (c *Engine) refused(h Host) string {
	if r := c.State.refusal; r.reason != "" && r.token == c.token(h) {
		return r.reason
	}
	return ""
}
