package gitread

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
)

// Exercise the real cache, stdin and output paths without spawning Git.
func BenchmarkSummaryWindows(b *testing.B) {
	const count = 40_000
	cfg := SSHConfig{Host: "summary.test"}
	binding := NewBinding(Executor{SSH: cfg})
	ctx := WithBinding(b.Context(), binding)
	h := &HistoryIndex{endpoint: cfg, binding: binding}
	for i := range count {
		h.ids = append(h.ids, fmt.Sprintf("%016x%024x", uint64(i)*0x9e3779b97f4a7c15, i+1))
	}
	all := make([]Commit, count)
	for i, id := range h.ids {
		all[i] = Commit{OID: id, Message: "title", Author: "A", Time: 1, SummaryOnly: true, originalSummary: true}
		if i+1 < count {
			all[i].Parents = []string{h.ids[i+1]}
		}
	}
	for _, kind := range []string{"cold", "prefix", "gaps", "shift", "writable"} {
		b.Run(kind, func(b *testing.B) {
			var previous []Commit
			var stream strings.Builder
			ends := []int{0}
			for i, c := range all {
				if kind == "prefix" && i < 200 || kind == "gaps" && i%4 != 1 || kind == "shift" && i != 0 || kind == "writable" {
					previous = append(previous, c)
					continue
				}
				fmt.Fprintf(&stream, "%s\x00%s\x00A\x001\x00title\x00", c.OID, strings.Join(c.Parents, " "))
				ends = append(ends, stream.Len())
			}
			offset := 0
			raw := stream.String()
			binding.runner = fakeGitRunner{run: noSummaryReplacements, stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
				n, err := io.Copy(io.Discard, q.Input)
				if err != nil {
					return gitResult{Err: err}
				}
				start := offset
				offset += int(n / 41)
				return gitResult{Err: parse(strings.NewReader(raw[ends[start]:ends[offset]]))}
			}}
			b.ReportAllocs()
			for b.Loop() {
				offset = 0
				rows, err := h.ReadSummaries(ctx, 0, count, previous)
				if err != nil || offset != len(ends)-1 || len(rows) != count || rows[count/2].OID != all[count/2].OID {
					b.Fatal("window", offset, err)
				}
			}
		})
	}
}
