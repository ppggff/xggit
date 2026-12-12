package graph

import (
	"fmt"
	"hash/maphash"
	"testing"

	"xggit/internal/gitread"
)

func TestCommitIndexMatchesLastPosition(t *testing.T) {
	commits := []gitread.Commit{{OID: ""}, {OID: "id"}, {OID: "id-more"}, {OID: "id"}}
	want := map[string]int{"": 0, "id-more": 2, "id": 3}
	rows := make([]Row, len(commits))
	for i := range commits {
		rows[i].Commit = &commits[i]
	}
	for _, index := range []*CommitIndex{IndexCommits(commits), IndexRows(rows), (&CommitIndex{commits: commits}).buildWide(len(commits)), (&CommitIndex{rows: rows}).buildWide(len(rows))} {
		for id, pos := range want {
			if got, ok := index.Lookup(id); !ok || got != pos {
				t.Fatalf("lookup %q: got %d, %t, want %d", id, got, ok, pos)
			}
		}
		if _, ok := index.Lookup("id-"); ok || index.MatchesOrder(commits) {
			t.Fatal("prefix matched or non-unique sequence accepted for lineage")
		}
	}
	for _, empty := range []*CommitIndex{nil, {}, IndexRows(nil), IndexCommits(nil)} {
		if _, ok := empty.Lookup(""); ok {
			t.Fatal("hit in empty index")
		}
	}
}

func TestCommitIndexCollisionWrapsAndChecksFullID(t *testing.T) {
	const width = 8
	x := &CommitIndex{seed: maphash.MakeSeed(), slots: make([]uint32, width)}
	// Place three keys and one miss at the same initial slot at the end
	// of the table. The second key must wrap, the miss must probe past it.
	for i := 0; len(x.commits) < 4; i++ {
		id := fmt.Sprintf("%040x", i)
		if maphash.String(x.seed, id)%width == width-1 {
			x.commits = append(x.commits, gitread.Commit{OID: id})
		}
	}
	for i := range 3 {
		slot, prefix := x.slot(x.oid(i))
		x.slots[slot] = prefix | uint32(i+1)
	}
	for i := range 4 {
		got, found := x.Lookup(x.oid(i))
		if found != (i < 3) || found && got != i {
			t.Fatalf("collision at %d: got %d, %t", i, got, found)
		}
	}
	// Even equal hash prefixes cannot turn a different OID into a hit.
	_, prefix := x.slot(x.oid(3))
	x.slots[width-1] = prefix | 1
	if _, ok := x.Lookup(x.oid(3)); ok {
		t.Fatal("hash collision accepted as an OID match")
	}
}

func BenchmarkVisibleCommitIndex(b *testing.B) {
	const count = 78228
	rows := make([]Row, count)
	commits := make([]gitread.Commit, count)
	for i := range commits {
		commits[i].OID = fmt.Sprintf("%040x", i)
		rows[i].Commit = &commits[i]
	}
	b.Run("map", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			index := make(map[string]int, count)
			for i := range rows {
				index[rows[i].Commit.OID] = i
			}
			for i := range rows {
				if got, ok := index[rows[i].Commit.OID]; !ok || got != i {
					b.Fatal(i)
				}
			}
		}
	})
	b.Run("positions", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			index := IndexRows(rows)
			for i := range rows {
				if got, ok := index.Lookup(rows[i].Commit.OID); !ok || got != i {
					b.Fatal(i)
				}
			}
		}
	})
}
