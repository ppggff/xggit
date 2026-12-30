// Package preferencefile preserves the byte format of the shared settings file.
package preferencefile

import (
	"encoding/json"
	"xggit/internal/bookmark"
	"xggit/internal/gitread"
	"xggit/internal/preferences"
	"xggit/internal/themeedit"
	"xggit/internal/typeface"
)

// File is the flat settings document in its historical key order.
// Checkpoints and recovery manifests identify the file by its bytes.
// Keep other features' records in place between the settings groups so
// encoding/json can write it directly, without a second encoding pass.
type File[Search, Session, Visit, Recents any] struct {
	preferences.ControlValues
	SSHProfiles map[string]gitread.SSHConfig
	preferences.ProgramValues
	Searches      map[string][]Search
	OpenSessions  []Session
	ActiveRepo    string
	Font          string
	CustomThemes  map[string]themeedit.Definition
	Theme         string
	SidebarHidden bool
	preferences.ReadingValues
	Sidebar, History, Files  float32
	RecentRepos              []string
	RepositoryBrowserHistory []Visit `json:",omitempty"`
	NavigatorRecent          Recents
	Stars                    map[string][]bookmark.Bookmark
	Recent                   map[string][]bookmark.Bookmark

	preferences.UpdateValues
	Typefaces typeface.Set `json:",omitempty"`
}

// Values is the subset owned by the settings window. Maps and slices are
// borrowed, just as in a value copy of the file.
func (p File[S, P, V, R]) Values() preferences.Values {
	return preferences.Values{
		ControlValues: p.ControlValues, ProgramValues: p.ProgramValues,
		Font: p.Font, Theme: p.Theme, ReadingValues: p.ReadingValues,
		UpdateValues: p.UpdateValues, Typefaces: p.Typefaces,
	}
}

// WithValues changes only application settings on a candidate copy. It
// neither saves the file nor replaces records owned by other features.
func (p File[S, P, V, R]) WithValues(v preferences.Values) File[S, P, V, R] {
	p.ControlValues, p.ProgramValues = v.ControlValues, v.ProgramValues
	p.Font, p.Theme, p.ReadingValues = v.Font, v.Theme, v.ReadingValues
	p.UpdateValues, p.Typefaces = v.UpdateValues, v.Typefaces
	return p
}

// WithoutLegacySessions drops the settings mirror after the workspace has
// taken ownership. The caller still owns the original in-memory preferences.
func (p File[Search, Session, Visit, Recents]) WithoutLegacySessions() File[Search, Session, Visit, Recents] {
	p.OpenSessions = nil
	p.ActiveRepo = ""
	return p
}

// Encode writes legacy session fields only while the workspace has no
// separate durable session. An update backup always includes that session.
func (p File[Search, Session, Visit, Recents]) Encode(separateWorkspace bool) ([]byte, error) {
	if separateWorkspace {
		p = p.WithoutLegacySessions()
	}
	return json.MarshalIndent(p, "", "  ")
}
