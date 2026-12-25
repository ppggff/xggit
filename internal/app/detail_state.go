package app

import (
	"path/filepath"
)

func (p *page) revealFileParents(path string) {
	for dir := filepath.Dir(path); !p.treeCollapsed && dir != "." && dir != ""; dir = filepath.Dir(dir) {
		p.openDirs.Add(filepath.ToSlash(dir))
	}
}

// A mode request is not an applied reading state until its data is ready.
func requestedDetailMode(p *page) int {
	if p.detail.next.mode != nil {
		return *p.detail.next.mode
	}
	return p.mode
}
