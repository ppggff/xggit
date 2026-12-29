// Package browse shows the folders of this computer or of an SSH server. The
// user opens a repository from there, or fills in where one is.
package browse

import (
	"cmp"
	"path/filepath"
	"slices"
	"strings"

	"xggit/internal/connectionform"
	"xggit/internal/gitread"
)

// State is what the user has chosen in the window. It lasts as long as the
// window; only the visits are kept. Methods that change something return a copy.
type State struct {
	open     bool
	session  uint64
	source   source
	address  string // as typed
	query    string
	selected string
	lost     bool // what was selected is no longer shown
	hidden   bool // folders whose name starts with a dot are shown
	order    string
	draft    Draft  // that takes the folder; empty when a repository is to be opened
	typed    source // the server that the draft describes itself, if it does
}

// source is a place that has folders.
type source struct {
	id, label string
	server    connectionform.Server
}

const (
	local        = "local"
	profile      = "saved:" // and its ID
	typedServer  = "catalog-draft"
	defaultOrder = "name-asc"
	parent       = ".."
)

type directoryOrder struct {
	value, label         string
	modified, descending bool
}

// The command and menu use the same choices. Modification-time ties
// always use ascending names, regardless of the primary direction.
var orders = [...]directoryOrder{
	{value: defaultOrder, label: "名称升序"},
	{value: "name-desc", label: "名称降序", descending: true},
	{value: "modified-desc", label: "修改时间从新到旧", modified: true, descending: true},
	{value: "modified-asc", label: "修改时间从旧到新", modified: true},
}

func orderBy(value string) (directoryOrder, bool) {
	for _, order := range orders {
		if order.value == value {
			return order, true
		}
	}
	return directoryOrder{}, false
}

// listing is a folder that has been read, in the order in which it is shown.
type listing struct {
	path    string
	entries []gitread.RepositoryDirectory
}

func (s State) Open() bool      { return s.open }
func (s State) Session() uint64 { return s.session }

func (s State) picking() bool { return s.draft != Draft{} }

func (s State) sortOrder() string { return cmp.Or(s.order, defaultOrder) }

// at shows another source, from its start.
func (s State) at(v source) State {
	return State{open: true, session: s.session, source: v, hidden: s.hidden, order: s.order, draft: s.draft, typed: s.typed}
}

// closed keeps the session, so that the next window has another one.
func (s State) closed() State { return State{session: s.session} }

func (s State) choosing(name string) State {
	s.selected, s.lost = name, false
	return s
}

func (s State) shows(name string) bool {
	return (s.hidden || !strings.HasPrefix(name, ".")) && strings.Contains(strings.ToLower(name), strings.ToLower(strings.TrimSpace(s.query)))
}

// visible are the folders that pass the filter.
func (s State) visible(l listing) []gitread.RepositoryDirectory {
	var entries []gitread.RepositoryDirectory
	for _, entry := range l.entries {
		if s.shows(entry.Name) {
			entries = append(entries, entry)
		}
	}
	return entries
}

func (s State) contains(l listing, name string) bool {
	if name == parent {
		return l.hasParent()
	}
	return s.shows(name) && slices.ContainsFunc(l.entries, func(entry gitread.RepositoryDirectory) bool { return entry.Name == name })
}

// kept gives up a selection that is no longer shown. Without this, opening
// would silently take the folder around it.
func (s State) kept(l listing) State {
	if s.selected != "" && !s.contains(l, s.selected) {
		s.selected, s.lost = "", true
	}
	return s
}

// filtered selects the only folder that a filter leaves.
func (s State) filtered(l listing, before string) State {
	s = s.kept(l)
	if strings.TrimSpace(s.query) != "" {
		if matches := s.visible(l); len(matches) == 1 {
			return s.choosing(matches[0].Name)
		}
	} else if strings.TrimSpace(before) != "" {
		// Clearing the filter goes back to the folder that is shown.
		s.lost = false
	}
	return s
}

// arrived shows a folder that was asked for as typed.
func (s State) arrived(before, now listing, typed string) State {
	if s.address == typed {
		s.address = now.path
	}
	if now.path != before.path {
		s.query, s.selected, s.lost = "", "", false
		return s
	}
	return s.kept(now)
}

// target is the folder that would be opened or chosen, or "".
func (s State) target(l listing) string {
	if s.address != l.path || s.selected == parent || s.lost || s.selected == "" && strings.TrimSpace(s.query) != "" {
		return ""
	}
	if s.selected == "" {
		return l.path
	}
	return filepath.Join(l.path, s.selected)
}

func (l listing) hasParent() bool { return l.path != "" && filepath.Dir(l.path) != l.path }

// sorted returns the listing in another order. Folders of an unknown age are
// last.
func (l listing) sorted(order directoryOrder) listing {
	l.entries = slices.Clone(l.entries)
	slices.SortFunc(l.entries, func(a, b gitread.RepositoryDirectory) int {
		if order.modified {
			if (a.Modified == 0) != (b.Modified == 0) {
				if a.Modified == 0 {
					return 1
				}
				return -1
			}
			if a.Modified != b.Modified {
				if order.descending {
					return cmp.Compare(b.Modified, a.Modified)
				}
				return cmp.Compare(a.Modified, b.Modified)
			}
		}
		byName := cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.Name, b.Name))
		if !order.modified && order.descending {
			return -byName
		}
		return byName
	})
	return l
}

// visited puts a folder in front of those shown before. Each source keeps 20,
// all of them together 160.
func visited(prior []Visit, v Visit) []Visit {
	visits := []Visit{v}
	count := 1
	for _, old := range prior {
		if len(visits) == 160 {
			break
		}
		if old == v || old.Source == v.Source && count >= 20 {
			continue
		}
		visits = append(visits, old)
		if old.Source == v.Source {
			count++
		}
	}
	return visits
}
