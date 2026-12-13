package gitread

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

func TestSummaryBatchWindowsAndRepeatedRetries(t *testing.T) {
	const start, count = 77, 2430
	cfg := SSHConfig{Host: "summary.test"}
	for _, sparse := range []bool{false, true} {
		binding := NewBinding(Executor{SSH: cfg})
		ctx := WithBinding(t.Context(), binding)
		h := &HistoryIndex{endpoint: cfg, binding: binding}
		for i := range start + count + 2 {
			h.ids = append(h.ids, fmt.Sprintf("%040x", i+1))
		}
		var previous []Commit
		var wanted []int
		for i := start; i < start+count; i++ {
			if i < start+180 || i >= start+count-2 || sparse && i%5 == 0 {
				previous = append(previous, Commit{OID: h.ids[i], SummaryOnly: true, originalSummary: true, Message: "cached", Parents: []string{h.ids[i+1]}})
			} else {
				wanted = append(wanted, i)
			}
		}
		offset, calls := 0, 0
		binding.runner = fakeGitRunner{run: noSummaryReplacements, stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
			in, ok := q.Input.(*historyIDReader)
			if !ok || (in.positions != nil) != sparse {
				t.Fatal("unexpected position storage", sparse)
			}
			data, err := io.ReadAll(iotest.OneByteReader(in))
			if err != nil {
				t.Fatal(err)
			}
			ids := strings.Fields(string(data))
			if calls < 3 && len(ids) != 1000>>calls {
				t.Fatal("unexpected retry size", calls, len(ids))
			}
			var out strings.Builder
			title := "read"
			if calls < 2 {
				title = "old"
			}
			for j, id := range ids {
				pos := wanted[offset+j]
				if id != h.ids[pos] {
					t.Fatal("wrong input", offset, j)
				}
				fmt.Fprintf(&out, "%s\x00%s\x00A\x001\x00%s\x00", id, h.ids[pos+1], title)
			}
			if err := parse(iotest.OneByteReader(strings.NewReader(out.String()))); err != nil {
				return gitResult{Err: err}
			}
			calls++
			if calls < 3 {
				return gitResult{Err: context.DeadlineExceeded}
			}
			offset += len(ids)
			return gitResult{}
		}}
		rows, err := h.ReadSummaries(ctx, start, count, previous)
		if err != nil || len(rows) != count || offset != len(wanted) {
			t.Fatal(sparse, len(rows), offset, err)
		}
		read := 0
		for i, c := range rows {
			want := "cached"
			if read < len(wanted) && start+i == wanted[read] {
				read++
				want = "read"
			}
			if c.Message != want || c.OID != h.ids[start+i] || !slices.Equal(c.Parents, h.ids[start+i+1:start+i+2]) {
				t.Fatal(sparse, i, c)
			}
		}
		rows[0].Parents[0] = "changed"
		if previous[0].Parents[0] != h.ids[start+1] {
			t.Fatal("reused writable parents")
		}
	}
}

func TestSummaryBatchRejectsUnexpectedIDsAfterReusedPrefix(t *testing.T) {
	cfg := SSHConfig{Host: "summary.test"}
	b := NewBinding(Executor{SSH: cfg})
	ctx := WithBinding(t.Context(), b)
	h := &HistoryIndex{endpoint: cfg, binding: b}
	for i := range 8 {
		h.ids = append(h.ids, fmt.Sprintf("%040x", i+1))
	}
	prev := []Commit{{OID: h.ids[2], SummaryOnly: true, originalSummary: true}}
	// The requested window starts at 2 and asks Git for 3, 4 and 5.
	for _, slots := range [][]int{{2, 3, 4}, {3, 5, 4}, {3, 4}, {3, 4, 5, 6}} {
		b.runner = fakeGitRunner{run: noSummaryReplacements, stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
			var out strings.Builder
			for _, slot := range slots {
				fmt.Fprintf(&out, "%s\x00\x00A\x001\x00msg\x00", h.ids[slot])
			}
			return gitResult{Err: parse(strings.NewReader(out.String()))}
		}}
		if rows, err := h.ReadSummaries(ctx, 2, 4, prev); err == nil || rows != nil {
			t.Fatal("accepted invalid sequence", slots, err)
		}
	}
}
