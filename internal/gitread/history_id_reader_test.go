package gitread

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestHistoryIDReaderMatchesLogStdin(t *testing.T) {
	var ids []string
	for i := range 1503 {
		width := 40
		if i%3 == 1 {
			width = 64
		}
		ids = append(ids, fmt.Sprintf("%0*x", width, i+1))
	}
	original := slices.Clone(ids)
	for _, positions := range [][]int{nil, {}, {0}, {1502, 0, 2, 2, 1, 80}} {
		var expected strings.Builder
		if positions == nil {
			for _, id := range ids {
				expected.WriteString(id + "\n")
			}
		} else {
			for _, index := range positions {
				expected.WriteString(ids[index] + "\n")
			}
		}
		for _, width := range []int{1, 2, 39, 40, 41, 42, 64, 65, 66, 4096, 32768, 128 << 10} {
			r := &historyIDReader{ids: ids, positions: positions}
			if n, err := r.Read(nil); n != 0 || err != nil && err != io.EOF {
				t.Fatal("empty read", n, err)
			}
			buf := make([]byte, width)
			var got strings.Builder
			for {
				n, err := r.Read(buf)
				if n == 0 && err == nil {
					t.Fatal("no progress")
				}
				got.Write(buf[:n])
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			if got.String() != expected.String() {
				t.Fatal("wrong stream", positions, width, got.Len(), expected.Len())
			}
			if n, err := r.Read(buf); n != 0 || err != io.EOF {
				t.Fatal("unstable EOF")
			}
		}
	}
	if !slices.Equal(ids, original) {
		t.Fatal("changed input")
	}
}

func TestHistoryIDReaderIndependentRestarts(t *testing.T) {
	ids := []string{strings.Repeat("a", 40), strings.Repeat("b", 40)}
	full := strings.Join(ids, "\n") + "\n"
	first := &historyIDReader{ids: ids}
	prefix := make([]byte, 45)
	if _, err := io.ReadFull(first, prefix); err != nil || string(prefix) != full[:45] {
		t.Fatal("partial", err)
	}
	retry := &historyIDReader{ids: ids}
	if got, err := io.ReadAll(retry); err != nil || string(got) != full {
		t.Fatal("retry", err)
	}
	if got, err := io.ReadAll(first); err != nil || string(got) != full[45:] {
		t.Fatal("remaining", err)
	}
}

func TestListedHistoryRejectsMalformedBatchWithoutPartialMatches(t *testing.T) {
	ids := []string{strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)}
	calls := 0
	binding := NewBinding(Executor{})
	binding.runner = fakeGitRunner{stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
		input, err := io.ReadAll(q.Input)
		if err != nil || calls >= 2 || string(input) != ids[calls]+"\n" {
			t.Fatalf("batch %d input %q, error %v", calls+1, input, err)
		}
		calls++
		if calls == 1 {
			return gitResult{Err: parse(strings.NewReader(ids[0] + "\x00"))}
		}
		return gitResult{Err: parse(strings.NewReader("broken\x00"))}
	}}
	got, err := (&Repo{}).listedHistoryIDs(WithBinding(t.Context(), binding), Query{Text: "example"}, "作者", historyIDList{ids: ids, batchSize: 1})
	if err == nil || got != nil || calls != 2 {
		t.Fatalf("got %v, error %v after %d batches", got, err, calls)
	}
}

func BenchmarkHistoryLogInput(b *testing.B) {
	for _, n := range []int{200, 78_228} {
		var input, output strings.Builder
		for i := range n {
			fmt.Fprintf(&input, "%040x\x00", i+1)
			fmt.Fprintf(&output, "%040x\x00%040x\x00A\x001700000000\x00subject\x00", i+1, i+2)
		}
		ids, err := parseHistoryIDs(strings.NewReader(input.String()))
		if err != nil {
			b.Fatal(err)
		}
		for _, kind := range []string{"identity", "summaries"} {
			b.Run(fmt.Sprintf("%s/%d", kind, n), func(b *testing.B) {
				binding := NewBinding(Executor{})
				ctx := WithBinding(b.Context(), binding)
				h := &HistoryIndex{binding: binding, ids: ids, shallow: map[string]bool{}}
				r := &Repo{}
				binding.runner = fakeGitRunner{stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
					// Mirror the trace reader in the process adapter.
					size, err := io.Copy(io.Discard, io.TeeReader(q.Input, io.Discard))
					if err != nil || size != int64(input.Len()) {
						b.Fatal(size, err)
					}
					if kind == "identity" {
						return gitResult{Err: parse(strings.NewReader(""))}
					}
					return gitResult{Err: parse(strings.NewReader(output.String()))}
				}}
				b.ReportAllocs()
				for b.Loop() {
					if kind == "identity" {
						if _, err := r.listedHistoryIDs(ctx, Query{Text: "none"}, "作者", historyIDList{ids: ids}); err != nil {
							b.Fatal(err)
						}
					} else if rows, err := h.ReadSummaries(ctx, 0, n, nil); err != nil || len(rows) != n {
						b.Fatal(len(rows), err)
					}
				}
			})
		}
	}
}
