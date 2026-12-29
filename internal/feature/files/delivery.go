package files

import (
	"xggit/internal/gitread"
)

// MergePaths replaces a provisional first row. Do not copy its counts onto
// a different path, mutate the worker result, or share the selected counters.
func (s State) MergePaths(rows []gitread.File, current string, file gitread.File, revision bool) State {
	s.files, s.counted = copyFiles(rows), nil
	if len(s.files) > 0 && s.files[0].Path == current {
		s.files[0].Stats = copyStats(file.Stats)
	}
	return s.WithPartial(false).Arranged(revision, true)
}
func (s State) FailedRead(tree bool) State {
	s = s.WithPartial(false).Emptied()
	if tree {
		return s.WithoutDirectory()
	}
	return s.Reset()
}
func (s State) BeginChanges(issue string) State {
	return s.WithoutDirectory().WithStatisticsError(issue).Reset()
}
func (s State) LoadedTree(root *Directory, whole bool) State {
	return s.WithOptions(s.Options().WithWhole(whole)).WithDirectory(root, true)
}
