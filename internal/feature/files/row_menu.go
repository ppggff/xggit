package files

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/filetreeview"
	"xggit/internal/gitread"
)

type menuInput struct {
	cmdexec.Empty
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Target     string `json:"target,omitempty"`
	Path       string `json:"path,omitempty"`
	Revision   string `json:"revision,omitempty"`
	Kind       string `json:"kind,omitempty"`
}

// RowContext supplies read-only facts from the page, clipboard and blob.
// The list owns the menu and its enabled commands for a single target.
type RowContext struct {
	Target
	Text                       func(string) string
	Known                      func(string) bool
	Copies                     func(string, func(kind, target, label, text string))
	Valid                      func() bool
	Loading, Conflicts, Module bool
	Current                    string
	Side                       func() int
	Destination                func(gitread.File, int, bool) (rev, path string, valid bool)
}

func (s State) RowMenu(target string, c RowContext) ([]filetreeview.MenuItem, Actions) {
	folder := s.Tree().IsFolder(target)
	target = Path(target)
	file, ok := s.Listed(target)
	if !c.Known(target) || c.Loading || !c.Valid() {
		return nil, nil
	}
	text := c.Text
	menu := Actions{}
	item := func(label, id string, args menuInput, disabled bool) filetreeview.MenuItem {
		args.Repository, args.Page = c.Repository, c.Page
		return menu.Item(label, id, args, disabled, false)
	}
	actions := func(side int) []filetreeview.MenuItem {
		historyRev, historyPath, history := c.Destination(file, side, true)
		blameRev, blamePath, blame := c.Destination(file, side, false)
		return []filetreeview.MenuItem{
			item(text("文件历史"), "file.history", menuInput{Path: historyPath, Revision: historyRev}, !history),
			item("Blame", "file.blame", menuInput{Path: blamePath, Revision: blameRev}, !blame || file.Mode == "160000" || file.Status == "submodule" || c.Module && file.Path == c.Current),
		}
	}
	var items []filetreeview.MenuItem
	c.Copies(target, func(kind, key, label, value string) {
		if folder && kind == "file-old-path" {
			return
		}
		items = append(items, item(text(label), "clipboard.copy", menuInput{Kind: kind, Target: key, Revision: cmdkernel.Key(value)}, false))
	})
	if folder || !ok {
		return items, menu
	}
	items = append(items, filetreeview.MenuItem{Separator: true})
	items = append(items, actions(c.Side())...)
	if !c.Conflicts {
		items = append(items, filetreeview.MenuItem{Label: text("新版本"), Children: actions(0)}, filetreeview.MenuItem{Label: text("旧版本"), Children: actions(1)})
	}
	return items, menu
}
