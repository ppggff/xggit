package app

import "xggit/internal/address"

// Change list entries describe a whole change. A displayed or selected
// diff also names its side. Always look up a rename by its change-row path.
func fixedDiffAddress(repo objectRepo, emptyTree, old, next, path string) (address.Address, bool) {
	if path == "" || old == next || !fixedFileRevision(next) || next == emptyTree {
		return address.Address{}, false
	}
	loc := gitAddress(repo, "diff/"+path)
	if old != "" && old == emptyTree {
		return loc.With("commit", next), true
	}
	if !fixedFileRevision(old) {
		return address.Address{}, false
	}
	return loc.With("old", old).With("new", next), true
}

func (d displayedTarget) fixedAddress(repo objectRepo, emptyTree string) (address.Address, bool) {
	switch d.kind {
	case "diff":
		if loc, ok := fixedDiffAddress(repo, emptyTree, d.old, d.new, d.listPath); ok {
			return loc.With("side", d.side), true
		}
	case "file":
		return fixedDiffAddress(repo, emptyTree, d.old, d.new, d.listPath)
	case "source":
		if d.path != "" && fixedFileRevision(d.version) {
			return gitAddress(repo, "blob/"+d.path).With("rev", d.version), true
		}
	}
	return address.Address{}, false
}

func objectFileAddress(repo objectRepo, p *page, path string) string {
	// A tree lists the objects at the tree revision, including paths that
	// have no patch. Selection and the active reader must not change the URI.
	if p.mode == 1 && p.directory != nil {
		target := displayedTarget{kind: "source", version: p.comparison.New, path: path}
		if loc, ok := target.fixedAddress(repo, p.repo.EmptyTree); ok {
			return loc.String()
		}
		return ""
	}
	if p.preview == 1 && path == p.sourcePath && p.hasSource() {
		if loc, ok := p.displayedReading().fixedAddress(repo, p.repo.EmptyTree); ok {
			return loc.String()
		}
	}
	if loc, ok := fixedDiffAddress(repo, p.repo.EmptyTree, p.comparison.Old, p.comparison.New, path); ok {
		return loc.String()
	}
	return ""
}
