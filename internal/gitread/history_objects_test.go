package gitread

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

func TestIndexedFullHistoryBatchesKeepGitOrderAndErrors(t *testing.T) {
	ids := []string{strings.Repeat("a", 40), strings.Repeat("b", 64), strings.Repeat("f", 40), strings.Repeat("d", 64)}
	var stream strings.Builder
	parents := []string{ids[2] + " " + ids[1], ids[2], ids[3] + "\u2003" + ids[3], ""}
	for i, id := range ids {
		fmt.Fprintf(&stream, " %s \x00%s\x00author\x00e\x00%d\x00committer\x00%d\x00c\x00row %d\n\x00", id, parents[i], i, i+1, i)
	}
	raw := stream.String()
	var commandErr error
	b := NewBinding(Executor{})
	b.runner = fakeGitRunner{stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
		input, err := io.ReadAll(q.Input)
		if err != nil || len(input) == 0 {
			t.Fatal("empty request", err)
		}
		if err := parse(iotest.OneByteReader(strings.NewReader(raw))); err != nil {
			return gitResult{Err: err}
		}
		return gitResult{Err: commandErr}
	}}
	ctx := WithBinding(t.Context(), b)
	got, err := readHistoryObjectBatch(ctx, "/repo", ids)
	want, parseErr := parseCommits([]byte(raw))
	if err != nil || parseErr != nil || !EqualCommitWindows(got, want) {
		t.Fatal("different indexed data", err, parseErr)
	}
	got[1].Parents[0] = "edited"
	if ids[2] != strings.Repeat("f", 40) || got[0].Parents[0] != ids[2] {
		t.Fatal("shared mutable parent slice")
	}
	reordered := slices.Clone(ids)
	reordered[0], reordered[1] = ids[1], ids[0]
	commandErr = errors.New("git failed after partial output")
	for _, request := range [][]string{ids[:1], append(slices.Clone(ids), ids[3]), reordered} {
		if rows, err := readHistoryObjectBatch(ctx, "/repo", request); !errors.Is(err, commandErr) || rows != nil {
			t.Fatal("masked command error", rows, err)
		}
	}
	commandErr = nil
	for _, request := range [][]string{ids[:1], append(slices.Clone(ids), ids[3]), reordered} {
		if rows, err := readHistoryObjectBatch(ctx, "/repo", request); err == nil || rows != nil {
			t.Fatal("published mismatching objects", rows, err)
		}
	}
}

func BenchmarkIndexedHistoryObjects(b *testing.B) {
	const count = 10000
	var source strings.Builder
	for i := range count {
		fmt.Fprintf(&source, "%016x%024x\x00", uint64(i)*0x9e3779b97f4a7c15, i+1)
	}
	ids, err := parseHistoryIDs(strings.NewReader(source.String()))
	if err != nil {
		b.Fatal(err)
	}
	for _, kind := range []string{"linear", "near", "far"} {
		var records strings.Builder
		for i, id := range ids {
			next := i + 1
			if kind == "near" && i%2 == 0 {
				next += 3
			}
			if kind == "far" {
				next += 99
			}
			parent := ids[next%count]
			if kind == "near" && i%13 == 0 {
				parent += " " + ids[(i+9)%count]
			}
			fmt.Fprintf(&records, "%s\x00%s\x00A\x00a@test\x00123\x00C\x00456\x00c@test\x00subject\n\nbody\n\x00", id, parent)
		}
		binding := NewBinding(Executor{})
		binding.runner = fakeGitRunner{stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
			if n, err := io.Copy(io.Discard, q.Input); err != nil || n != int64(source.Len()) {
				b.Fatal(n, err)
			}
			return gitResult{Err: parse(strings.NewReader(records.String()))}
		}}
		b.Run(kind, func(b *testing.B) {
			ctx := WithBinding(b.Context(), binding)
			b.ReportAllocs()
			for b.Loop() {
				rows, err := readHistoryObjectBatch(ctx, "/repo", ids)
				if err != nil || len(rows) != len(ids) {
					b.Fatal(len(rows), err)
				}
			}
		})
	}
}
