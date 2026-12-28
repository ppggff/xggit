package pages

import (
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// Selection identifies the file's owner. Changing context or column
// layout can invalidate a displayed snapshot without losing the file.
type Selection struct {
	Commit, Scope string
	Pair          gitread.Comparison
	Mode          int
}

func (s State) Selection() Selection {
	return Selection{Commit: s.commit.OID, Scope: s.target.Scope, Pair: s.target.Comparison, Mode: s.mode}
}

type DetailKey struct {
	Selection
	Side                   int
	Full, OnlyFile, Follow bool
	QueryPath              string
	Kind                   pagekind.Kind
}

func (s State) DetailKey(full, follow bool, queryPath string) DetailKey {
	return DetailKey{Selection: s.Selection(), Side: s.target.Side, Full: full, OnlyFile: s.onlyFile, Follow: follow, QueryPath: queryPath, Kind: s.kind}
}
func (k DetailKey) Matches(old DetailKey) bool {
	return k.Selection == old.Selection && k.Side == old.Side && k.Full == old.Full &&
		(k.Kind != pagekind.File || k.OnlyFile == old.OnlyFile && k.Follow == old.Follow && k.QueryPath == old.QueryPath)
}
func (d PendingDetail[P]) TargetPending(matches func() bool) bool {
	return d.next.Selected && !matches()
}

func (s State) HistoryReplacesDetail(busy, hasTarget bool) bool {
	return busy && (s.kind.Traits().List != pagekind.Commits || hasTarget)
}

// A snapshot is available. A file-only read would require a different
// snapshot key, so it cannot justify displaying a matching snapshot.
// Keep the live composer mounted while reloading the same detail.
type DetailDisplay struct {
	SameDetail, SamePath, Editing, Loading, Busy, ReplacingHistory bool
}

func (d PendingDetail[P]) DisplaySnapshot(v DetailDisplay) bool {
	return v.SameDetail && v.SamePath && (!v.Editing || v.Loading) && d.next.Mode == nil &&
		(d.next.Selected || v.Busy || v.ReplacingHistory)
}

type WorkingStatus struct {
	Loading, Busy, Dirty, RefreshPending bool
	Failure                              string
}

func (s State) WorkingCounts(v WorkingStatus, counts func() map[string]int) map[string]int {
	if s.kind != pagekind.Working || v.Loading || v.Busy || v.Failure != "" || v.Dirty || v.RefreshPending {
		return nil
	}
	return counts()
}
