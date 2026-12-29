package body

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/filebodyview"
)

type MenuInput struct {
	cmdexec.Empty
	Columns         string  `json:"columns,omitempty"`
	WrapEditor      string  `json:"wrapEditor,omitempty"`
	Wrap            *bool   `json:"wrap,omitempty"`
	Side            string  `json:"side,omitempty"`
	IgnoreSpace     *bool   `json:"ignoreSpace,omitempty"`
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Scope           string  `json:"scope,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	Context         string  `json:"context,omitempty"`
	Direction       string  `json:"direction,omitempty"`
	Whitespace      *bool   `json:"whitespace,omitempty"`
	Repository      string  `json:"repository,omitempty"`
	Page            string  `json:"page,omitempty"`
	Target          string  `json:"target,omitempty"`
	Path            string  `json:"path,omitempty"`
	Revision        string  `json:"revision,omitempty"`
	Kind            string  `json:"kind,omitempty"`
	Query           *string `json:"query,omitempty"`
	Panel           string  `json:"panel,omitempty"`
	Visible         *bool   `json:"visible,omitempty"`
}

// Addressed sets only the parameters declared by the registered command.
// Global requests such as repo.open do not accept a page.
func (v MenuInput) Addressed(id string, parameters []feature.Parameter, repository, page string) MenuInput {
	if id == "editor.configure" {
		v.Scope = "page"
	}
	hasRepository, hasPage := feature.AddressFields(parameters)
	if hasRepository {
		v.Repository = repository
	}
	if hasPage {
		v.Page = page
	}
	return v
}

// MenuBuilder is borrowed while preparing one detached surface. Register
// returns a key, leaving executable requests on the original frame.
type MenuBuilder struct {
	Text, Short func(string) string
	Register    func(id string, args MenuInput, fixedKey string, disabled bool) string
}

func (f MenuBuilder) item(label, id string, args MenuInput, disabled, checked bool) filebodyview.MenuItem {
	key := f.Register(id, args, "", disabled)
	return filebodyview.MenuItem{Key: key, Label: label, Disabled: disabled, Checked: checked}
}
func (f MenuBuilder) control(label, tip, icon, id string, args MenuInput, disabled, selected bool) filebodyview.Control {
	item := f.item(label, id, args, disabled, selected)
	return filebodyview.Control{Key: item.Key, Label: label, Tooltip: tip, Icon: icon, Disabled: disabled, Selected: selected}
}
func (f MenuBuilder) CopyPath(label, kind, target, value string) filebodyview.MenuItem {
	return f.item(f.Text(label), "clipboard.copy", MenuInput{Kind: kind, Target: target, Revision: cmdkernel.Key(value)}, false, false)
}
func (f MenuBuilder) copyCurrent(path string) filebodyview.MenuItem {
	disabled := path == ""
	key := f.Register("clipboard.copy", MenuInput{Kind: "path", Target: path}, "copy-path", disabled)
	return filebodyview.MenuItem{Key: key, Label: f.Text("复制文件路径"), Disabled: disabled}
}
