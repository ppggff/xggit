package gitread

import (
	"context"
	"fmt"
	"testing"
)

func TestPackedSummariesPreserveCompleteTraversal(t *testing.T) {
	for _, width := range []int{40, 64} {
		const n = 2051
		index := &HistoryIndex{ids: make([]string, n)}
		rows := make([]Commit, n)
		for i := range n {
			index.ids[i] = fmt.Sprintf("%0*x", width, i+1)
		}
		for i := range rows {
			c := &rows[i]
			*c = Commit{OID: index.ids[i], SummaryOnly: true, originalSummary: true, Message: fmt.Sprintf("主题 %d \xff", i), Author: "author", Time: int64(i-42) << 32}
			if i+1 < n {
				c.Parents = []string{index.ids[i+1]}
			}
		}
		rows[0].Parents = []string{index.ids[5], index.ids[1], "unloaded"}
		rows[34].Parents = []string{}
		rows[35].Parents = nil
		rows[84].Parents = []string{"boundary"}
		rows[n-1].Parents = []string{index.ids[0]}
		data := index.PackSummaries(t.Context(), rows)
		if data == nil || len(data.exceptions) != 5 {
			t.Fatal("unexpected exceptions")
		}
		got := data.Expand(t.Context())
		if !EqualCommitWindows(got, rows) {
			t.Fatal("lost order, fields or parent shape", width)
		}
		got[0].Parents[1] = "changed"
		got[1].Parents = append(got[1].Parents, "appended")
		got[2].Parents[0] = "changed"
		got[10].Message = "edited"
		if !EqualCommitWindows(data.Expand(t.Context()), rows) || got[3].Parents[0] != index.ids[4] {
			t.Fatal("aliasing in restored parent lists")
		}
		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		if data.Expand(canceled) != nil || index.PackSummaries(canceled, rows) != nil {
			t.Fatal("canceled window returned data")
		}
	}
}
func TestPackedSummariesRejectUntrustedRows(t *testing.T) {
	ctx := t.Context()
	base := HistoryIndex{ids: []string{"tip", "root"}}
	tip := Commit{SummaryOnly: true, originalSummary: true, OID: "tip", Parents: []string{"root"}}
	root := Commit{SummaryOnly: true, originalSummary: true, OID: "root"}
	for _, edit := range []func(*HistoryIndex, *Commit){
		func(h *HistoryIndex, c *Commit) { h.prefixOnly = true },
		func(h *HistoryIndex, c *Commit) { h.endpoint.Host = "ssh.invalid" },
		func(h *HistoryIndex, c *Commit) { h.query.Text = "condition" },
		func(h *HistoryIndex, c *Commit) { h.query.Follow = true },
		func(h *HistoryIndex, c *Commit) { h.shallow = map[string]bool{"tip": true} },
		func(h *HistoryIndex, c *Commit) { c.SummaryOnly = false },
		func(h *HistoryIndex, c *Commit) { c.originalSummary = false },
		func(h *HistoryIndex, c *Commit) { c.Shallow = true },
		func(h *HistoryIndex, c *Commit) { c.OID = "another" },
		func(h *HistoryIndex, c *Commit) { *c = c.WithIdentity(CommitIdentity{Email: "not empty"}) },
		func(h *HistoryIndex, c *Commit) { *c = c.WithIdentity(CommitIdentity{CommitTime: 42}) },
	} {
		h, last := base, root
		edit(&h, &last)
		if h.PackSummaries(ctx, []Commit{tip, last}) != nil {
			t.Fatal("accepted a non-reusable traversal", h, last)
		}
	}
	if base.PackSummaries(ctx, nil) != nil || base.PackSummaries(ctx, []Commit{tip}) != nil {
		t.Fatal("accepted partial history")
	}
}
