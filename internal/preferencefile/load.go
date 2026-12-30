package preferencefile

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"

	"xggit/internal/bookmark"
	"xggit/internal/preferences"
)

// Path keeps a packaged QA state directory ahead of the runtime override.
// Ordinary builds use the environment first, then any packaged default.
func Path(fixed, packaged string) string {
	if d := fixed; d != "" {
		return filepath.Join(d, "settings.json")
	}
	if d := os.Getenv("XGGIT_STATE_DIR"); d != "" {
		return filepath.Join(d, "settings.json")
	}
	if d := packaged; d != "" {
		return filepath.Join(d, "settings.json")
	}
	d, e := os.UserConfigDir()
	if e != nil {
		return ""
	}
	return filepath.Join(d, "xggit", "settings.json")
}

const (
	defaultSidebar = 235
	defaultHistory = 290
	defaultFiles   = 270
)

func Defaults[S, P, V, R any](openers []string) File[S, P, V, R] {
	p := File[S, P, V, R]{Sidebar: defaultSidebar, History: defaultHistory, Files: defaultFiles, Stars: map[string][]bookmark.Bookmark{}, Recent: map[string][]bookmark.Bookmark{}}
	p = p.WithValues(preferences.Defaults())
	p.ToolbarOrder = slices.Clone(openers)
	return p
}

// Read starts from a fresh set of defaults. Missing files keep defaults.
// A malformed document discards even the fields decoded before the error.
// A missing toolbar order is migrated in memory only.
func Read[S, P, V, R any](path string, defaults func() File[S, P, V, R]) (File[S, P, V, R], error) {
	p := defaults()
	openers := p.ToolbarOrder
	p.ToolbarOrder = nil
	var problem error
	if data, err := os.ReadFile(path); err == nil {
		if err = json.Unmarshal(data, &p); err != nil {
			p = defaults()
			problem = err
		}
	}
	if p.Stars == nil {
		p.Stars = map[string][]bookmark.Bookmark{}
	}
	if p.Recent == nil {
		p.Recent = map[string][]bookmark.Bookmark{}
	}
	p = p.WithValues(p.Values().Known(openers))
	if p.Sidebar < 100 {
		p.Sidebar = defaultSidebar
	}
	if p.History < 100 {
		p.History = defaultHistory
	}
	if p.Files < 100 {
		p.Files = defaultFiles
	}
	return p, problem
}
