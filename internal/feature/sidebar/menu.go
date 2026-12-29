package sidebar

import (
	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/navigationview"
)

type MenuInput struct {
	cmdexec.Empty
	FoldersFirst    *bool  `json:"foldersFirst,omitempty"`
	StarredFirst    *bool  `json:"starredFirst,omitempty"`
	Reset           *bool  `json:"reset,omitempty"`
	Worktree        string `json:"worktree,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
	Enabled         *bool  `json:"enabled,omitempty"`
	Sort            string `json:"sort,omitempty"`
	Mode            string `json:"mode,omitempty"`
	Group           string `json:"group,omitempty"`
	Name            string `json:"name,omitempty"`
	Direction       string `json:"direction,omitempty"`
	Repository      string `json:"repository,omitempty"`
	Page            string `json:"page,omitempty"`
	Target          string `json:"target,omitempty"`
	Path            string `json:"path,omitempty"`
	Revision        string `json:"revision,omitempty"`
	Kind            string `json:"kind,omitempty"`
	Panel           string `json:"panel,omitempty"`
	Tree            string `json:"tree,omitempty"`
	Visible         *bool  `json:"visible,omitempty"`
	Expanded        *bool  `json:"expanded,omitempty"`
}

// MenuPage fills an omitted page only when the registered command and
// its selectors require one. An explicit page always wins.
type MenuPage struct {
	Present  bool
	Required func(id, kind, panel string) bool
}

func (p MenuPage) Needs(id, given, kind, panel string) bool {
	return given == "" && p.Present && p.Required(id, kind, panel)
}

// Copy, location and object menus are explicitly bound to the opening
// page. A panel action is not tied to a repository. The host supplies both
// identities, never a string from the native event.
func (p MenuPage) Bind(id string, args MenuInput) (repository, page bool) {
	switch id {
	case "clipboard.copy", "history.locate", "worktree.activate", "tag.open":
		return true, p.Present
	}
	return id != "layout.panel", p.Needs(id, args.Page, args.Kind, args.Panel)
}

// ReferenceActions borrows facts from the original owner while computing
// labels and enabled operations. It owns no native views or executors.
type ReferenceActions struct {
	Worktree, Branch    string
	HasPrimary, Dynamic bool
	Refs                []gitread.Ref
	Stars               []bookmark.Bookmark
	Decoration
}
type MenuBuilder struct {
	ReferenceActions
	Page            MenuPage
	PagePath        string
	Order           func(string) (Order, bool)
	GroupOrder      func(string) Order
	Fixed           bool
	ReferenceMode   string
	HiddenCount     int
	ScopeValues     func() (included, hidden map[string]bool)
	FavoritesSource func() Source
	Copy            func(kind, target string) (string, error)
	Register        func(label, id string, args MenuInput, disabled, checked, repository, page bool) navigationview.MenuItem
}

func (m MenuBuilder) Item(label, id string, args MenuInput, disabled, checked bool) navigationview.MenuItem {
	repo, page := m.Page.Bind(id, args)
	return m.Register(label, id, args, disabled, checked, repo, page)
}
