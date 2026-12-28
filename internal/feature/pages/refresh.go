package pages

import (
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
)

// Resolve the first step before invalidating any cached work. A local
// list and a busy primary reader never start repository discovery.
type RefreshStep uint8

const (
	RefreshRepository RefreshStep = iota
	RefreshLocal
	DeferRefresh
	ReopenRepository
	ResumeSnapshot
)

func (s State) RefreshStep(busy bool) RefreshStep {
	if s.kind == pagekind.Todo {
		return RefreshLocal
	}
	if busy {
		return DeferRefresh
	}
	return RefreshRepository
}
func RepositoryRefresh(offline bool, restoring func() bool) RefreshStep {
	if offline {
		return ReopenRepository
	}
	if restoring() {
		return ResumeSnapshot
	}
	return RefreshRepository
}
func DeferredRefresh(before feature.LifecycleSummary) feature.LifecycleSummary {
	before.Phase = "refresh-deferred"
	return before
}
func Refreshed(after feature.LifecycleSummary, v historyread.Repository) feature.LifecycleSummary {
	after.References, after.Worktrees, after.Stashes = len(v.Refs), len(v.Worktrees), len(v.Stashes)
	return after
}
func (s State) RefreshesSingleFile(module bool) bool {
	return module || s.kind == pagekind.Compare && s.target.StandaloneWorktreeFile(s.currentPath)
}

type DetailRefresh struct {
	Single bool
	File   gitread.File
	Reopen string
}

func (s State) RefreshDetail(module bool) DetailRefresh {
	if !s.RefreshesSingleFile(module) {
		return DetailRefresh{Reopen: s.currentPath}
	}
	file := s.File()
	// Restoration may have ended before the file was read.
	if file.Path == "" {
		file.Path = s.currentPath
	}
	return DetailRefresh{Single: true, File: file}
}
