package clipboard

import (
	"xggit/internal/filecontent"
	"xggit/internal/filereading"
	"xggit/internal/gitread"
)

// Path describes the one file or folder admitted by the current tree.
// An empty value has no copy actions.
type Path struct {
	target, old string
	folder      bool
}

func VisiblePath(target, current string, loading bool, lookup func() (gitread.File, bool, bool)) Path {
	if target == "" || loading {
		return Path{}
	}
	file, listed, folder := lookup()
	if !listed && !folder && target != current {
		return Path{}
	}
	v := Path{target: target, folder: folder}
	if listed {
		v.old = file.OldPath
	}
	return v
}
func (v Path) Known() bool { return v.target != "" }
func (v Path) Options(repo *gitread.Repo) []Option {
	if !v.Known() {
		return nil
	}
	return Paths(v.target, v.old, v.folder, repo)
}

// HeaderOptions exposes only the displayed ranges, including the original
// section names from the installed document, while a partial diff is open.
func HeaderOptions(diff, busy, loading bool, reading func() (filereading.DiffView, error), document func() string, sections *filecontent.DiffHeaders) []Option {
	if !diff || busy || loading {
		return nil
	}
	view, err := reading()
	if err != nil {
		return nil
	}
	headers := view.Headers
	if len(view.Visible) > 0 {
		headers = make([]string, len(view.Visible))
		for i, h := range view.Visible {
			headers[i] = sections.Header(h)
		}
	}
	if len(headers) == 0 {
		return nil
	}
	return Headers(document(), headers)
}
func ResolveMetadata(kind, target string, repo *gitread.Repo, refs []gitread.Ref, worktrees []gitread.Worktree, paths, headers func() []Option) (string, error) {
	var values []Option
	switch kind {
	case "file-name", "file-path", "file-absolute", "file-old-path":
		values = paths()
	case "hunk-header", "hunk-section":
		values = headers()
	}
	return Metadata(kind, target, values, repo, refs, worktrees)
}
func PageTargets(paths, headers []Option) []Target {
	return targetLists(paths, headers)
}
