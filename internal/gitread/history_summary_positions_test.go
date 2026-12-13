package gitread

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

type testSummaryPositions struct {
	trusted bool
	found   map[string]int
	lookups int
}

func (p *testSummaryPositions) MatchesOrder([]Commit) bool { return p.trusted }
func (p *testSummaryPositions) Lookup(id string) (int, bool) {
	p.lookups++
	i, ok := p.found[id]
	return i, ok
}

func TestIndexedSummaryHitsRequireExactIDAndOriginalSource(t *testing.T) {
	cfg := SSHConfig{Host: "summary.test"}
	b := NewBinding(Executor{SSH: cfg})
	h := &HistoryIndex{endpoint: cfg, binding: b}
	var previous []Commit
	pos := &testSummaryPositions{trusted: true, found: map[string]int{}}
	for i := range 9 {
		id := fmt.Sprintf("%040x", i+1)
		h.ids = append(h.ids, id)
		pos.found[id] = i
		previous = append(previous, Commit{OID: id, Message: "cached", SummaryOnly: true, originalSummary: true, Parents: []string{"old"}})
	}
	previous[2].originalSummary = false
	previous[3].SummaryOnly = false
	pos.found[h.ids[4]] = 1
	pos.found[h.ids[5]] = -1
	pos.found[h.ids[6]] = len(previous)
	delete(pos.found, h.ids[7])
	ctx := WithBinding(t.Context(), b)
	var requested []string
	b.runner = fakeGitRunner{run: noSummaryReplacements, stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
		input, err := io.ReadAll(q.Input)
		if err != nil {
			t.Fatal(err)
		}
		requested = strings.Fields(string(input))
		var raw strings.Builder
		for _, id := range requested {
			fmt.Fprintf(&raw, "%s\x00\x00A\x001\x00read\x00", id)
		}
		return gitResult{Err: parse(strings.NewReader(raw.String()))}
	}}
	rows, err := h.ReadIndexedSummaries(ctx, 1, 8, previous, pos)
	if err != nil || pos.lookups != 8 || !slices.Equal(requested, h.ids[2:8]) || len(rows) != 8 {
		t.Fatal("unverified index hit", requested, pos.lookups, err)
	}
	for i, c := range rows {
		message := "read"
		if i == 0 || i == len(rows)-1 {
			message = "cached"
		}
		if c.OID != h.ids[i+1] || c.Message != message {
			t.Fatal(i, c)
		}
	}
	rows[0].Parents[0] = "changed"
	if previous[1].Parents[0] != "old" {
		t.Fatal("shared writable parent")
	}
	// A rejected index must preserve the last eligible duplicate, and
	// continue to ignore restored or complete records with the same ID.
	pos.trusted = false
	dup := previous[1]
	dup.Message = "latest"
	previous = append(previous, dup)
	dup.originalSummary = false
	dup.Message = "restored"
	previous = append(previous, dup)
	pos.lookups = 0
	rows, err = h.ReadIndexedSummaries(ctx, 1, 1, previous, pos)
	if err != nil || pos.lookups != 0 || len(rows) != 1 || rows[0].Message != "latest" {
		t.Fatal("fallback changed duplicate handling", pos.lookups, rows, err)
	}
}

// Compare the cost of rebuilding a temporary lookup with accepting a
// preexisting lookup. The fake positions isolate reuse from graph building.
func BenchmarkSummaryPositionReuse(b *testing.B) {
	const n = 40_000
	cfg := SSHConfig{Host: "summary.test"}
	binding := NewBinding(Executor{SSH: cfg})
	binding.runner = fakeGitRunner{run: noSummaryReplacements}
	h := &HistoryIndex{endpoint: cfg, binding: binding, ids: make([]string, n)}
	ctx := WithBinding(b.Context(), binding)
	previous := make([]Commit, n)
	pos := &testSummaryPositions{trusted: true, found: make(map[string]int, n)}
	for i := range n {
		id := fmt.Sprintf("%040x", i+1)
		h.ids[n-1-i] = id
		previous[i] = Commit{OID: id, Message: "cached", SummaryOnly: true, originalSummary: true}
		pos.found[id] = i
	}
	for _, count := range []int{200, n} {
		for _, indexed := range []bool{false, true} {
			b.Run(fmt.Sprintf("count=%d/indexed=%t", count, indexed), func(b *testing.B) {
				var source SummaryPositions
				if indexed {
					source = pos
				}
				b.ReportAllocs()
				for b.Loop() {
					rows, err := h.ReadIndexedSummaries(ctx, 0, count, previous, source)
					if err != nil || len(rows) != count || rows[count-1].OID != h.ids[count-1] {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
