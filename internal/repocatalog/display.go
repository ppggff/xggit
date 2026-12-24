package repocatalog

import (
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// SortedIDs lists the entries, sources or profiles of a catalog in a fixed order.
func SortedIDs[T any](values map[string]T) []string {
	return slices.Sorted(maps.Keys(values))
}

// Label is the name an entry was given, or the one its path gives it.
func (e Entry) Label() string {
	if e.Name != "" && e.Name != ".git" {
		return e.Name
	}
	s := e.Sources[e.DefaultSourceID]
	if s.Local != nil {
		name := filepath.Base(s.Local.Path)
		if name == ".git" {
			return filepath.Base(filepath.Dir(s.Local.Path))
		}
		return name
	}
	if s.SSH != nil {
		return path.Base(strings.TrimSuffix(s.SSH.Path, "/.git"))
	}
	return e.ID
}

// SourceDisplay tells the user where a source is.
func (c Catalog) SourceDisplay(s Source) string {
	if s.Local != nil {
		return s.Local.Path
	}
	if s.SSH == nil {
		return ""
	}
	return strings.TrimSuffix(c.Connections[s.SSH.ConnectionID].Endpoint(), "/") + s.SSH.Path
}
