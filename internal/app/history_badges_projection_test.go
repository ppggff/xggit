package app

import (
	"slices"
	"testing"

	"xggit/internal/gitread"
)

func TestHistoryBadgeWindowAndRowMenuHaveIdenticalTargets(t *testing.T) {
	_, s := sidebarScaleFixture(1)
	doc := referenceBadgeDocument(2)
	id, other := doc.OID(0), doc.OID(1)
	s.worktrees = []gitread.Worktree{
		{Path: "/b/same", Head: id},
		{Path: "/a/same", Head: id},
		{Path: "/outside", Head: "outside"},
	}
	if empty := visibleCommitBadges(s, referenceBadgeDocument(0)); len(empty) != 0 {
		t.Fatal("empty comparison exposed badges")
	}
	out := visibleCommitBadges(s, doc)
	if len(out) != 2 || !slices.Equal(out[id], commitRowBadges(s, id)) || !slices.Equal(out[other], commitRowBadges(s, other)) {
		t.Fatal("unexpected visible keys or inconsistent row menu", len(out))
	}
	row := out[id]
	if len(row) != 5 || row[0].historyKey() != "worktree:"+s.repo.Path || row[1].upstream != s.refs[1].Name || row[2].kind != "tag" || row[3].path != "/b/same" || row[4].path != "/a/same" {
		t.Fatal("lost synthetic HEAD, tracking pair, tag or stable worktree order", row)
	}
	if len(out[other]) != 2 || len(commitRowBadges(s, "outside")) != 1 || commitRowBadges(s, "unrelated") != nil {
		t.Fatal("menu must only include the clicked commit")
	}
	// Changes made in place must affect new menus and leave published values alone.
	s.refs[1].OID = other
	s.worktrees[0].Path = "/c/moved"
	s.repo.Branch = "new-topic"
	next := visibleCommitBadges(s, doc)
	if next[id][0].label != "HEAD → new-topic" || next[id][1].upstream != "" || len(next[other]) != 3 || !slices.Equal(next[id], commitRowBadges(s, id)) {
		t.Fatal("stale reference snapshot", next)
	}
	if row[0].label != "HEAD" || row[1].upstream == "" || row[3].path != "/b/same" {
		t.Fatal("old snapshot changed", row)
	}
	next[other][0].label = "mutated"
	if commitRowBadges(s, other)[0].label == "mutated" {
		t.Fatal("returned badges alias the reference snapshot")
	}
}

func TestHistoryBadgeTrackingUsesWholeReferenceSnapshot(t *testing.T) {
	s := badgeFixture()
	remote := s.refs[1]
	remote.OID = "elsewhere"
	s.refs = append(s.refs, remote)
	if s.referenceLookup().tracking != nil || commitRowBadges(s, "a")[0].upstream != "" || len(commitRowBadges(s, remote.OID)) != 1 {
		t.Fatal("last reference must decide the upstream")
	}
	s.refs[0].OID = remote.OID
	// The last matching remote folds by full name even when a previous
	// duplicate points into a different filtered row.
	if badges := commitRowBadges(s, remote.OID); len(badges) != 1 || badges[0].upstream != remote.Name {
		t.Fatal("matching tip lost", badges)
	}
	for _, b := range commitRowBadges(s, "a") {
		if b.target == remote.Name {
			t.Fatal("old duplicate was shown as an independent upstream", b)
		}
	}
	s.refs[0].OID = ""
	s.refs[len(s.refs)-1].OID = ""
	if len(commitRowBadges(s, "")) != 2 || s.referenceLookup().tracking != nil {
		t.Fatal("empty tips must never form a tracking pair")
	}
}
