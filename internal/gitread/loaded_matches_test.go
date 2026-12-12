package gitread

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

func TestLoadedHistoryMembershipPreservesEveryOccurrence(t *testing.T) {
	ctx := t.Context()
	repo := &Repo{}
	query := Query{Kind: "提交信息", Text: "hit"}
	for _, n := range []int{0, 1, 2, 3, 63, 64, 65, 127, 128, 129, 257} {
		for _, density := range []int{0, 1, 3, 5, 7, 8} {
			idx := repo.newHistoryIndex(ctx, Query{})
			rows := make([]Commit, n)
			wanted := map[string]bool{}
			for i := range n {
				// The same object can occur on either side of the initial partition.
				id := fmt.Sprintf("%040x", i%max(1, n-5)+1)
				idx.ids = append(idx.ids, id)
				rows[i] = Commit{OID: id, Time: int64(i)}
				if i%8 < density {
					rows[i].Message = "HIT"
					wanted[id] = true
				}
			}
			var expected []Commit
			var ids []string
			for _, c := range rows {
				if wanted[c.OID] {
					expected = append(expected, c)
					ids = append(ids, c.OID)
				}
			}
			got, h, err := repo.FilterLoadedHistory(ctx, query, idx, rows)
			if err != nil || h == nil || !EqualCommitWindows(got, expected) || !slices.Equal(h.ids, ids) {
				t.Fatal("wrong membership or order", n, density, err)
			}
			if len(got) != cap(got) || len(h.ids) != cap(h.ids) || (expected == nil) != (got == nil) || (ids == nil) != (h.ids == nil) {
				t.Fatal("result retained unused rows", n, density)
			}
			if len(got) > 0 {
				got[0].Message = "changed"
				h.ids[0] = "changed"
				if rows[0].Message == "changed" || idx.ids[0] == "changed" {
					t.Fatal("result aliases input storage")
				}
			}
		}
	}
}

func TestLoadedHistoryCombinedReadsOnlyUnresolvedRows(t *testing.T) {
	for _, firstMissing := range []int{0, 1, 62, 64, 65} {
		b := NewBinding(Executor{})
		ctx := WithBinding(t.Context(), b)
		r := &Repo{}
		h := r.newHistoryIndex(ctx, Query{})
		rows := make([]Commit, 65)
		for i := range rows {
			id := fmt.Sprintf("%040x", i+1)
			h.ids = append(h.ids, id)
			rows[i] = Commit{OID: id}
			if i < firstMissing {
				rows[i].Message = "needle"
			}
		}
		var calls atomic.Int32
		b.runner = fakeGitRunner{
			run: func(_ context.Context, q gitQuery) gitResult {
				if q.Operation != "for-each-ref" {
					return gitResult{Err: fmt.Errorf("unexpected %s", q.Operation)}
				}
				// A ref outside the indexed scope cannot change the result size.
				raw := "refs/heads/needle\x00" + strings.Repeat("f", 40) + "\x00\x00commit\x00\x001\x00\n"
				return gitResult{Output: []byte(raw)}
			},
			stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
				calls.Add(1)
				if q.Input == nil {
					return gitResult{Err: fmt.Errorf("missing input")}
				}
				raw, err := io.ReadAll(q.Input)
				if err != nil || !slices.Equal(strings.Fields(string(raw)), h.ids[firstMissing:]) {
					return gitResult{Err: fmt.Errorf("wrong undecided objects: %q", raw)}
				}
				// Both identity queries claim the last row. Count it once.
				return gitResult{Err: parse(strings.NewReader(h.ids[len(rows)-1] + "\x00"))}
			},
		}
		got, idx, err := r.FilterLoadedHistory(ctx, Query{Kind: "提交", Text: "needle"}, h, rows)
		want := slices.Clone(h.ids[:firstMissing])
		commands := int32(0)
		if firstMissing < len(rows) {
			want = append(want, h.ids[len(rows)-1])
			commands = 2
		}
		if err != nil || idx == nil || !slices.Equal(idx.ids, want) || len(got) != len(want) || calls.Load() != commands {
			t.Fatal("combined scope", firstMissing, calls.Load(), err)
		}
	}
}
