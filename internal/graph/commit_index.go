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
	slots   []int
	unique  int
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
	x.seed = maphash.MakeSeed()
	x.slots = make([]int, 1<<bits.Len(uint(n+n/2)))
	for i := range n {
		slot, prefix := x.slot(x.oid(i))
		if x.slots[slot] == 0 {
			x.unique++
		}
		x.slots[slot] = prefix | (i + 1) // Last occurrence wins.
	}
	return x
}

// Positions fit in the low bits used for addressing. The other bits let
// probes skip unrelated rows without dereferencing their commit records.
// Always verify the complete OID on a potential match.
func (x *CommitIndex) slot(id string) (int, int) {
	mask := len(x.slots) - 1
	hash := int(maphash.String(x.seed, id))
	prefix := hash &^ mask
	for i := hash & mask; ; i = (i + 1) & mask {
		entry := x.slots[i]
		if entry == 0 || entry&^mask == prefix && x.oid((entry&mask)-1) == id {
			return i, prefix
		}
	}
}

func (x *CommitIndex) Lookup(id string) (int, bool) {
	if x == nil || len(x.slots) == 0 {
		return 0, false
	}
	slot, _ := x.slot(id)
	if pos := x.slots[slot] & (len(x.slots) - 1); pos != 0 {
		return pos - 1, true
	}
	return 0, false
}

// MatchesOrder lets the lineage walk share a visible index only when it
// describes the complete, unfiltered traversal in exactly the same order.
func (x *CommitIndex) MatchesOrder(commits []gitread.Commit) bool {
	if x == nil || x.unique != len(commits) || len(x.rows)+len(x.commits) != len(commits) {
		return false
	}
	for i := range commits {
		if x.oid(i) != commits[i].OID {
			return false
		}
	}
	return true
}
