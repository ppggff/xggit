package pages

import (
	"strings"

	"xggit/internal/detailread"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

// FileLocation is the displayed selection supplied to both file menus and
// commands. Its paths and revisions are taken from the same change.
type FileLocation struct {
	Repo            *gitread.Repo
	Comparison      gitread.Comparison
	File            gitread.File
	Scope           string
	Side            int
	Current, Source string
}

func (v FileLocation) NavigationSide(preview int, patch bool) int {
	if preview == 0 && patch && v.Scope != "conflicts" {
		return 0
	}
	return v.Side
}

// Target uses the deleting commit for its history. Blame needs a surviving
// blob and may instead use the file from the earlier side of the change.
func (v FileLocation) Target(history bool) (string, string) {
	if history && v.Side == 0 && v.Scope == "" && historyread.FixedRevision(v.Comparison.New) && strings.HasPrefix(v.File.Status, "D") {
		return v.Comparison.New, v.File.Path
	}
	return detailread.FileSource(v.Repo, v.Comparison, v.File, v.Scope, v.Side)
}

// Open preserves an explicit revision. An implicit target can fall back
// to the installed source or a path supplied by the caller.
func (v FileLocation) Open(history bool, revision, path string) (rev, file string) {
	if revision != "" {
		if path == "" {
			path = v.Current
		}
		return revision, path
	}
	rev, file = v.Target(history)
	if rev == "" {
		rev = v.Source
	}
	if file == "" {
		file = v.Current
	}
	if path != "" {
		file = path
	}
	return
}

func FileDefaults(v map[string]string, history bool, location FileLocation) {
	v["revision"], v["path"] = location.Open(history, "", "")
}
func SideDefault(scope string) string {
	if scope == "conflicts" {
		return "ours"
	}
	return "old"
}

func (s State) LocationFor(repo *gitread.Repo, file gitread.File, side int) FileLocation {
	return FileLocation{Repo: repo, Comparison: s.target.Comparison, File: file, Scope: s.target.Scope, Side: side, Current: s.currentPath, Source: s.sourceRev}
}
func (s State) FileNavigationSide(patch bool) int {
	return (FileLocation{Scope: s.target.Scope, Side: s.target.Side}).NavigationSide(s.preview, patch)
}
func (s State) NavigationFile(repo *gitread.Repo, patch bool) FileLocation {
	return s.LocationFor(repo, s.File(), s.FileNavigationSide(patch))
}

// RestoresFile distinguishes rebuilding the same saved file from a new
// selection. In particular, changing sides may need to reveal the path.
func (s State) RestoresFile(path, saved string, comparison gitread.Comparison, mode, side int, scope string) bool {
	return comparison == s.Comparison() && saved == path && mode == s.Mode() && side == s.Side() && scope == s.Scope()
}
