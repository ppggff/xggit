package navigator

import (
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

// VisitWindow exposes only storage identity, size and immutable comparison.
// It cannot install a history or return a live page.
type VisitWindow[W any] interface {
	Len() int
	Loaded() bool
	SharesStart(W) bool
	SameStorage(W) bool
	SameEndpoints(W) bool
	Same(W) bool
}
type SavedWindow struct {
	PageID, Path, Commit string
	Count                int
	Target               readtarget.ReadingTarget
}

type InstalledWindow[O comparable, W any] struct {
	Page                                  O
	Window                                W
	Remote, History, Restoring, Comparing bool
	PageID, Location                      string
}

const largeVisitCommits = 2_000

// Only a complete local snapshot with a different query can surrender its
// large commit window. Same-context and SSH visits stay warm.
func ReleaseWindows[O comparable, S any, W VisitWindow[W]](n Trail[O, ReadingStop[O, S, W]], current InstalledWindow[O, W],
	snapshot func(*S) SavedWindow, changed func(ReadingStop[O, S, W]) bool) Trail[O, ReadingStop[O, S, W]] {
	if current.Remote || !current.History || current.Restoring || current.Comparing {
		return n
	}
	return n.Update(func(stop ReadingStop[O, S, W]) (ReadingStop[O, S, W], bool) {
		if stop.Page != current.Page || stop.Saved == nil || stop.Commits.Len() < largeVisitCommits {
			return stop, false
		}
		saved := snapshot(stop.Saved)
		if saved.Count != stop.Commits.Len() {
			return stop, false
		}
		if current.Window.Len() != 0 && stop.Commits.SharesStart(current.Window) {
			return stop, false
		}
		if saved.PageID != current.PageID || saved.Path != current.Location || saved.Commit != stop.Commit.OID || saved.Target != stop.ReadingTarget {
			return stop, false
		}
		if !changed(stop) {
			return stop, false
		}
		var empty W
		stop.Commits = empty
		stop.Commit = gitread.Commit{OID: stop.Commit.OID}
		stop.NeedsRestore = true
		return stop, true
	})
}

// ShareWindow replaces references to one equal immutable series. It tests
// at most one full window, even when many earlier stops have equal size.
func ShareWindow[O comparable, S any, W VisitWindow[W]](n Trail[O, ReadingStop[O, S, W]], v ReadingStop[O, S, W], current W, limit int,
	release func(Trail[O, ReadingStop[O, S, W]], O) Trail[O, ReadingStop[O, S, W]]) Trail[O, ReadingStop[O, S, W]] {
	if v.Commits.SameStorage(current) {
		n = release(n, v.Page)
	}
	if v.Commits.Len() == 0 || v.Commits.Len() > limit {
		return n
	}
	for i := n.Index(); i >= 0; i-- {
		prior := n.At(i)
		if prior.Page != v.Page || prior.Commits.Len() != v.Commits.Len() {
			continue
		}
		old := prior.Commits
		if old.SharesStart(v.Commits) {
			return n
		}
		if !old.SameEndpoints(v.Commits) {
			continue
		}
		if !old.Same(v.Commits) {
			return n
		}
		return n.Update(func(stop ReadingStop[O, S, W]) (ReadingStop[O, S, W], bool) {
			if stop.Page == v.Page && stop.Commits.SameStorage(old) {
				stop.Commits = v.Commits
				return stop, true
			}
			return stop, false
		})
	}
	return n
}

// PushReading binds the saved checkpoint before considering shared windows.
// Replacing an existing stop follows its separate replace-and-freeze path.
func PushReading[O comparable, S any, W VisitWindow[W]](n Trail[O, ReadingStop[O, S, W]], v ReadingStop[O, S, W],
	freeze func(Trail[O, ReadingStop[O, S, W]], ReadingStop[O, S, W]) ReadingStop[O, S, W],
	share func(Trail[O, ReadingStop[O, S, W]], ReadingStop[O, S, W]) Trail[O, ReadingStop[O, S, W]]) Trail[O, ReadingStop[O, S, W]] {
	var absent O
	if v.Page == absent {
		return n
	}
	v = freeze(n, v)
	v.NeedsRestore = !v.Commits.Loaded() && v.Saved != nil
	if n.Len() > 0 {
		n = share(n, v)
	}
	return n.Push(v)
}
