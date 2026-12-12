package gitread

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
)

func TestSummaryReadsRetryOnlyMissingObjectsAndRejectIncompleteStreams(t *testing.T) {
	cfg := SSHConfig{Host: "summary.test"}
	b := NewBinding(Executor{SSH: cfg})
	h := &HistoryIndex{binding: b, endpoint: cfg, path: "/repo"}
	for i := 0; i < 1200; i++ {
		h.ids = append(h.ids, fmt.Sprintf("%040x", i+1))
	}
	ctx := WithBinding(t.Context(), b)
	var calls []int
	fail := true
	b.runner = fakeGitRunner{stream: func(ctx context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
		raw, err := io.ReadAll(q.Input)
		if err != nil {
			t.Fatal(err)
		}
		ids := strings.Fields(string(raw))
		calls = append(calls, len(ids))
		if fail {
			fail = false
			return gitResult{Err: context.DeadlineExceeded}
		}
		var response strings.Builder
		for _, id := range ids {
			fmt.Fprintf(&response, "%s\x00\x00A\x001700000000\x00title\x00", id)
		}
		return gitResult{Err: parse(strings.NewReader(response.String()))}
	}}
	rows, err := h.ReadSummaries(ctx, 0, h.Len(), nil)
	if err != nil || !slices.Equal(calls, []int{1000, 500, 700}) {
		t.Fatal(calls, err)
	}
	for i, c := range rows {
		if !c.SummaryOnly || c.OID != h.ids[i] || c.Message != "title" {
			t.Fatal(i)
		}
	}
	h.ids = append([]string{strings.Repeat("e", 40)}, h.ids[:1199]...)
	calls = nil
	next, err := h.ReadSummaries(ctx, 0, h.Len(), rows)
	if err != nil || !slices.Equal(calls, []int{1}) || next[1].OID != rows[0].OID || next[0].OID != h.ids[0] {
		t.Fatal(calls, err)
	}
	canceled, stop := context.WithCancel(ctx)
	stop()
	if _, err = h.ReadSummaries(canceled, 0, h.Len(), next); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, out := range []string{"", h.ids[0] + "\x00\x00A\x001\x00truncated", h.ids[1] + "\x00\x00A\x001\x00wrong-order\x00"} {
		b.runner = fakeGitRunner{stream: func(_ context.Context, _ gitQuery, parse func(io.Reader) error) gitResult {
			return gitResult{Err: parse(strings.NewReader(out))}
		}}
		if _, err = h.ReadSummaries(ctx, 0, 1, nil); err == nil {
			t.Fatal("incomplete or reordered records accepted")
		}
	}
}

func TestSSHIndexTimeoutFallsBackToPinnedPages(t *testing.T) {
	cfg := SSHConfig{Host: "summary.test"}
	b := NewBinding(Executor{SSH: cfg})
	r := &Repo{Endpoint: cfg, Path: "", binding: b}
	tip := strings.Repeat("a", 40)
	calls := 0
	b.runner = fakeGitRunner{stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
		calls++
		if !slices.Contains(q.Args, tip) {
			t.Fatal("lost pinned tip")
		}
		switch calls {
		case 1, 2:
			return gitResult{Err: context.DeadlineExceeded}
		case 3:
			if !slices.Contains(q.Args, "--max-count=5000") || !slices.Contains(q.Args, "--skip=0") {
				t.Fatal(q.Args)
			}
			var out strings.Builder
			for i := 1; i <= 5000; i++ {
				fmt.Fprintf(&out, "%040x\x00", i)
			}
			return gitResult{Err: parse(strings.NewReader(out.String()))}
		case 4:
			if !slices.Contains(q.Args, "--skip=5000") {
				t.Fatal(q.Args)
			}
			return gitResult{Err: parse(strings.NewReader(tip + "\x00"))}
		default:
			t.Fatal("unexpected extra call")
		}
		return gitResult{}
	}}
	h, err := r.HistoryIndex(WithBinding(t.Context(), b), Query{Tips: []string{tip}})
	if err != nil || calls != 4 || h.Len() != 5001 || h.ids[5000] != tip {
		t.Fatal(err, calls)
	}
}

func TestSummaryCachesOnlyCompleteDetachedDetails(t *testing.T) {
	cfg := SSHConfig{Host: "summary.test"}
	b := NewBinding(Executor{SSH: cfg})
	ctx := WithBinding(t.Context(), b)
	r := &Repo{Endpoint: cfg, binding: b, details: &commitDetails{}}
	id, parent := strings.Repeat("a", 40), strings.Repeat("b", 40)
	row := Commit{SummaryOnly: true, OID: id, Message: "title"}
	calls := 0
	b.runner = fakeGitRunner{stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
		calls++
		if calls == 1 {
			return gitResult{Err: io.ErrUnexpectedEOF}
		}
		response := strings.Join([]string{id, parent, "A", "a@example.test", "1700000000", "C", "1700000001", "c@example.test", "title\n\nbody\n", ""}, "\x00")
		return gitResult{Err: parse(strings.NewReader(response))}
	}}
	if _, err := r.CompleteCommit(ctx, row); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	full, err := r.CompleteCommit(ctx, row)
	if err != nil || full.SummaryOnly || len(full.Parents) != 1 {
		t.Fatal(err, full)
	}
	full.Parents[0] = "changed"
	hit, err := r.CompleteCommit(ctx, row)
	if err != nil || calls != 2 || hit.Parents[0] != parent || !strings.Contains(hit.Message, "body") {
		t.Fatal(err, calls, hit)
	}
}

func TestSummaryPrefixRejectsDifferentOrder(t *testing.T) {
	cfg := SSHConfig{Host: "summary.test"}
	b := NewBinding(Executor{SSH: cfg})
	ctx := WithBinding(t.Context(), b)
	repo := &Repo{Endpoint: cfg, binding: b}
	id, other := strings.Repeat("a", 40), strings.Repeat("b", 40)
	q := Query{Tips: []string{id}, Limit: 1}
	b.runner = fakeGitRunner{stream: func(_ context.Context, query gitQuery, parse func(io.Reader) error) gitResult {
		if slices.Contains(query.Args, "--max-count=2") {
			return gitResult{Err: parse(strings.NewReader(id + "\x00\x00A\x001\x00one\x00" + other + "\x00\x00A\x001\x00two\x00"))}
		}
		return gitResult{Err: parse(strings.NewReader(other + "\x00" + id + "\x00"))}
	}}
	rows, prefix, err := repo.FirstSummaries(ctx, q)
	if err != nil || prefix.TotalKnown() || len(rows) != 1 || rows[0].OID != id {
		t.Fatal(err, rows)
	}
	if _, err = prefix.Resolve(ctx, repo, q); err == nil {
		t.Fatal("mismatched prefix accepted")
	}
}
