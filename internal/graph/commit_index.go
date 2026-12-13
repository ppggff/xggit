package graph

import (
	"hash/maphash"
	"math/bits"

	"xggit/internal/gitread"
)

// CommitIndex borrows one immutable row or commit sequence. Each slot holds
// a one-based position and a hash prefix, leaving OIDs in the source records.
// There are no deletions and at most two thirds of the slots are occupied.
type CommitIndex struct {
	rows    []Row
	commits []gitread.Commit
	seed    maphash.Seed
	slots   []uint32
	wide    map[string]int
	unique  int
}

// RowIndex only shares the immutable slots of this exact row generation.
// A copied, sliced, or independently assembled layout gets a fresh table.
func (l Layout) RowIndex() *CommitIndex {
	if index := l.publishedPositions(); index != nil {
		view := *index
		return &view
	}
	return IndexRows(l.Rows)
}

// PublishedCommitIndex reuses the position table only when all rows
// belong to this exact, unfiltered commit slice. Keep the commit slice
// (already needed for reuse) and let the old graph rows go.
func (l Layout) PublishedCommitIndex(cs []gitread.Commit) CommitIndex {
	index := l.publishedPositions()
	if index == nil || !l.ordered || len(l.Rows) != len(cs) || l.Rows[0].Commit != &cs[0] {
		return CommitIndex{}
	}
	view := *index
	view.rows, view.commits = nil, cs
	return view
}

func (l *Layout) publishedPositions() *CommitIndex {
	if index := l.positions; index != nil && len(index.rows) == len(l.Rows) &&
		len(l.Rows) > 0 && &index.rows[0] == &l.Rows[0] {
		return index
	}
	return nil
}

func IndexRows(rows []Row) *CommitIndex {
	return (&CommitIndex{rows: rows}).build(len(rows))
}

func IndexCommits(commits []gitread.Commit) *CommitIndex {
	return (&CommitIndex{commits: commits}).build(len(commits))
}

func (x *CommitIndex) oid(i int) string {
	if x.rows != nil {
		return x.rows[i].Commit.OID
	}
	return x.commits[i].OID
}

func (x *CommitIndex) build(n int) *CommitIndex {
	if n == 0 {
		return x
	}
	// Keep at least one hash bit above the position. Extremely large
	// histories can still use full-width positions without truncation.
	if n >= 1<<30 {
		return x.buildWide(n)
	}
	x.seed = maphash.MakeSeed()
	x.slots = make([]uint32, 1<<bits.Len(uint(n+n/2)))
	for i := range n {
		slot, prefix := x.slot(x.oid(i))
		if x.slots[slot] == 0 {
			x.unique++
		}
		x.slots[slot] = prefix | uint32(i+1) // Last occurrence wins.
	}
	return x
}

func (x *CommitIndex) buildWide(n int) *CommitIndex {
	x.wide = make(map[string]int, n)
	for i := range n {
		x.wide[x.oid(i)] = i
	}
	x.unique = len(x.wide)
	return x
}

// Positions fit in the low bits used for addressing. The other bits let
// probes skip unrelated rows without dereferencing their commit records.
// Always verify the complete OID on a potential match.
func (x *CommitIndex) slot(id string) (uint32, uint32) {
	mask := uint32(len(x.slots) - 1)
	hash := uint32(maphash.String(x.seed, id))
	prefix := hash &^ mask
	for i := hash & mask; ; i = (i + 1) & mask {
		entry := x.slots[i]
		if entry == 0 || entry&^mask == prefix && x.oid(int(entry&mask)-1) == id {
			return i, prefix
		}
	}
}

func (x *CommitIndex) Lookup(id string) (int, bool) {
	if x == nil {
		return 0, false
	}
	if len(x.slots) == 0 {
		position, ok := x.wide[id]
		return position, ok
	}
	slot, _ := x.slot(id)
	if pos := x.slots[slot] & uint32(len(x.slots)-1); pos != 0 {
		return int(pos) - 1, true
	}
	return 0, false
}

// MatchesOrder lets the lineage walk share a visible index only when it
// describes the complete, unfiltered traversal in exactly the same order.
func (x *CommitIndex) MatchesOrder(commits []gitread.Commit) bool {
	if x == nil || x.unique != len(commits) || len(x.rows)+len(x.commits) != len(commits) {
		return false
	}
	if len(commits) > 0 && len(x.commits) > 0 && &x.commits[0] == &commits[0] {
		return true
	}
	for i := range commits {
		if x.oid(i) != commits[i].OID {
			return false
		}
	}
	return true
}
