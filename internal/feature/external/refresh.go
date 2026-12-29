package external

import (
	"slices"
	"time"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

// Maintenance is idle work. A real command, foreground transition or
// dispatcher shutdown always takes priority, even for manual refresh.
func (w Window) MayMaintain(closing, dispatcher, command, opening bool, pending func() bool) bool {
	return w.Foreground() && !closing && dispatcher && !command && !opening && !pending()
}

func (d Display) NeedsRestart(previous Display, sameOwner, hasPage bool, path, previousPath string) bool {
	return !sameOwner || d != previous || hasPage && path != previousPath
}

type Activity struct{ Restoring, Primary, Detail, File, Tree bool }

func (a Activity) Ready() bool { return !a.Restoring && !a.Primary && !a.Detail && !a.File && !a.Tree }

// Dirty work has priority over background polling. A failed restore keeps
// its list target rather than being consumed as a new automatic read.
func (r Repository) NeedsRead(dirty, waiting, refresh, busy bool) bool {
	return dirty && !waiting && !refresh && !busy && r.issue == ""
}
func InputBlocked(composing, queued, modified, pending bool) bool {
	return composing || queued || modified || pending
}

func Working(kind pagekind.Kind, c gitread.Comparison) bool {
	return kind == pagekind.Working || c.Scope != "" || c.New == "WORKTREE"
}

func (r Repository) Poll(now time.Time, repo *gitread.Repo, working, refresh bool, path string, file gitread.File, module bool) (Repository, Check) {
	// Git status observes gitlinks. Reading their filesystem paths as regular
	// files would invalidate the observation on every check.
	if file.Mode == "160000" || file.Status == "submodule" || module {
		path = ""
	}
	return r.CheckAt(now.Add(Interval(repo))), r.Check(repo, working, path, refresh)
}

type RefreshKind uint8

const (
	NoRead RefreshKind = iota
	ReadHistory
	ReadChanges
	ReadFile
)

func Refresh(history bool, kind pagekind.Kind, target readtarget.ReadingTarget, path string) RefreshKind {
	if history {
		return ReadHistory
	}
	if !Working(kind, target.Comparison) {
		return NoRead
	}
	if kind == pagekind.Compare && target.StandaloneWorktreeFile(path) {
		return ReadFile
	}
	return ReadChanges
}

// PageKey owns a captured page and its two unordered sets. Only those sets
// are canonicalized. Reordering the history window itself changes the key.
func PageKey(saved any, selected, open []string, included, hidden map[string]bool) string {
	slices.Sort(selected)
	slices.Sort(open)
	return cmdkernel.Key([]any{saved, included, hidden})
}

// HistoryWindow keeps both ends of the displayed window, even for a single
// commit. folds and selected belong to this capture, not the live page.
func HistoryWindow(q gitread.Query, batch, loaded, limit int, folds map[string]bool, top, commit string, selected []string, n int, id func(int) string) historyread.WindowRequest {
	anchors := make([]string, 0, 4+len(selected))
	anchors = append(anchors, top, commit)
	anchors = append(anchors, selected...)
	if n > 0 {
		anchors = append(anchors, id(0), id(n-1))
	}
	return historyread.WindowRequest{Query: q, All: batch == 0, RestoreCount: loaded, AutoLimit: limit, Folds: folds, Anchors: anchors}
}

// Watch keeps the last file path across a transient absence of a page.
// The window holds the cancellable owner and supplies its identity check.
type Watch struct {
	display Display
	path    string
}

func Watching(d Display, path string) Watch { return Watch{d, path} }
func (w Watch) Retarget(d Display, sameOwner, hasPage bool, path string) (Watch, bool) {
	if !d.NeedsRestart(w.display, sameOwner, hasPage, path, w.path) {
		return w, false
	}
	if !hasPage {
		path = w.path
	}
	return Watching(d, path), true
}

// Follow defers a change of worktree while a check owns the old result.
func (r Repository) Follow(location string, busy bool) (Repository, bool) {
	if busy && r.location != location {
		return r, false
	}
	return r.At(location), true
}
