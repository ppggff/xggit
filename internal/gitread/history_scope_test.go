package gitread

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestFilteredLocateReadsOnlyIndexedObjects(t *testing.T) {
	for _, width := range []int{40, 64} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			first, second, outside := strings.Repeat("a", width), strings.Repeat("b", width), strings.Repeat("c", width)
			ids := []string{second, first, second}
			scope := Query{Tips: []string{outside}, Path: "old/file", Follow: true, Order: "topo"}
			binding := NewBinding(Executor{})
			ctx := WithBinding(t.Context(), binding)
			var mu sync.Mutex
			calls := map[string]int{}
			binding.runner = fakeGitRunner{
				run: func(_ context.Context, q gitQuery) gitResult {
					if q.Operation != "for-each-ref" {
						return gitResult{Err: fmt.Errorf("unexpected %s", q.Operation)}
					}
					return gitResult{Output: []byte("refs/heads/needle\x00" + outside + "\x00\x00commit\x00\x001\x00\n")}
				},
				stream: func(inherited context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
					if BindingFromContext(inherited) != binding || q.Operation != "log" || q.Input == nil ||
						!slices.Contains(q.Args, "--no-walk=unsorted") || !slices.Contains(q.Args, "--stdin") ||
						slices.Contains(q.Args, outside) || slices.Contains(q.Args, scope.Path) || slices.Contains(q.Args, "--follow") {
						return gitResult{Err: fmt.Errorf("unexpected traversal: %v", q.Args)}
					}
					data, err := io.ReadAll(q.Input)
					if err != nil || !slices.Equal(strings.Fields(string(data)), ids) {
						return gitResult{Err: fmt.Errorf("wrong indexed input: %q", data)}
					}
					for _, flag := range []string{"--grep=", "--author=", "--committer="} {
						if slices.Contains(q.Args, flag+"needle") {
							mu.Lock()
							calls[flag]++
							mu.Unlock()
							// Git may coalesce duplicate IDs. The scoped traversal
							// defines the final order, not the command's output.
							result := second
							if flag == "--committer=" {
								result = first
							}
							return gitResult{Err: parse(strings.NewReader(result + "\x00"))}
						}
					}
					return gitResult{Err: fmt.Errorf("no text predicate: %v", q.Args)}
				},
			}
			r := &Repo{}
			for _, kind := range []string{"提交", "提交信息", "作者", "提交者"} {
				got, err := r.MatchTerms(ctx, scope, ids, []HistoryTerm{{Kind: kind, Text: "needle"}})
				want := ids
				switch kind {
				case "提交信息", "作者":
					want = []string{second, second}
				case "提交者":
					want = []string{first}
				}
				if err != nil || !slices.Equal(got, want) {
					t.Fatalf("%s: got %v, want %v: %v", kind, got, want, err)
				}
			}
			if calls["--grep="] != 2 || calls["--author="] != 2 || calls["--committer="] != 2 {
				t.Fatal("unexpected number of Git reads", calls)
			}
			if got, err := r.MatchTerms(ctx, scope, nil, []HistoryTerm{{Kind: "提交", Text: "needle"}}); err != nil || got != nil {
				t.Fatal("empty scope searched HEAD", got, err)
			}
		})
	}
}

func TestFilteredLocateMatchesTraversal(t *testing.T) {
	dir, git := fixture(t)
	t.Setenv("GIT_COMMITTER_DATE", "2025-07-08T12:00:00Z")
	t.Setenv("GIT_AUTHOR_DATE", "2025-07-08T12:00:00Z")
	write(t, dir, "watch", "one")
	git("add", ".")
	git("commit", "--author=Alice <alice@example.test>", "-m", "Alpha", "-m", "Body needle")
	first := git("rev-parse", "HEAD")
	git("tag", "needle-tag")
	write(t, dir, "elsewhere", "outside")
	git("add", ".")
	git("commit", "-m", "Excluded needle")
	t.Setenv("GIT_COMMITTER_DATE", "2025-07-09T12:00:00Z")
	t.Setenv("GIT_COMMITTER_NAME", "Other committer")
	git("mv", "watch", "renamed")
	git("commit", "-m", "Move file")
	r, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	base := Query{Tips: []string{r.Head}, Order: "date"}
	scope := base
	scope.Path, scope.Follow = "renamed", true
	idx, err := r.HistoryIndex(t.Context(), scope)
	if err != nil || !slices.Equal(idx.IDs(), []string{r.Head, first}) {
		t.Fatal("unexpected followed scope", err)
	}
	for _, terms := range [][]HistoryTerm{
		{{Kind: "提交", Text: "needle"}},
		{{Kind: "提交", Text: "2025-07-09"}},
		{{Kind: "提交", Text: first[8:23]}},
		{{Kind: "提交", Text: "needle-tag"}},
		{{Kind: "提交", Text: "alice@example.test"}},
		{{Kind: "提交", Text: "^Mov(e|ing)", Regexp: true}},
		{{Kind: "提交信息", Text: "excluded"}},
		{{Kind: "提交信息", Text: "^body", Regexp: true}},
		{{Kind: "作者", Text: "Alice"}},
		{{Kind: "提交者", Text: "Other committer"}},
		{{Kind: "提交信息", Text: "alpha", Open: "!"}, {Kind: "提交者", Text: "Other", Or: true, Close: 1}},
		{{Kind: "提交", Text: "needle"}, {Kind: "提交 ID", Text: first[:8], Exclude: true}},
		{{Kind: "作者", Text: "Alice"}, {Kind: "提交信息", Text: "Move", Or: true}},
	} {
		want, err := r.MatchTerms(t.Context(), base, idx.IDs(), terms)
		if err != nil {
			t.Fatal(err)
		}
		got, err := r.MatchTerms(t.Context(), scope, idx.IDs(), terms)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%v: indexed %v vs traversal %v, err %v", terms, got, want, err)
		}
	}
	invalid := []HistoryTerm{{Kind: "提交信息", Text: "[", Regexp: true}}
	for _, ids := range [][]string{nil, idx.IDs()} {
		if _, err := r.MatchTerms(t.Context(), scope, ids, invalid); err == nil {
			t.Fatal("Git regexp error was suppressed", len(ids))
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.MatchTerms(ctx, scope, idx.IDs(), []HistoryTerm{{Kind: "提交", Text: "needle"}}); !errors.Is(err, context.Canceled) {
		t.Fatal("request ignored cancellation", err)
	}
}

func TestFilteredLocateTraversalBoundaries(t *testing.T) {
	first, tip := strings.Repeat("a", 40), strings.Repeat("b", 40)
	scope := Query{Tips: []string{tip}, Kind: "提交信息", Text: "scope"}
	ids := slices.Repeat([]string{first}, historyLocateBatchSize+1)
	r := &Repo{}
	for _, q := range []Query{scope, {Tips: scope.Tips, Since: "2025-01-01"}, {Tips: scope.Tips, Exact: []string{first}}, {Tips: scope.Tips, Filters: []HistoryFilter{{Path: "abc"}}}} {
		if !r.canMatchListedHistory(t.Context(), q, ids[:historyLocateBatchSize]) {
			t.Fatalf("filtered index was not eligible: %+v", q)
		}
	}
	remote := &Repo{Endpoint: SSHConfig{Host: "example.test"}}
	if !r.canMatchListedHistory(t.Context(), scope, ids) {
		t.Fatal("a second batch must not widen the traversal")
	}
	if remote.canMatchListedHistory(t.Context(), scope, ids[:1]) ||
		r.canMatchListedHistory(t.Context(), Query{Text: "scope"}, ids[:1]) || r.canMatchListedHistory(t.Context(), Query{Tips: []string{"HEAD"}, Path: "abc"}, ids[:1]) {
		t.Fatal("unsupported traversal allowed to supply revisions")
	}
	binding := NewBinding(Executor{})
	ctx := WithBinding(t.Context(), binding)
	var calls int
	binding.runner = fakeGitRunner{stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
		calls++
		if q.Operation != "log" || q.Input != nil || !slices.Contains(q.Args, tip) || slices.Contains(q.Args, "--stdin") {
			return gitResult{Err: fmt.Errorf("expected original traversal: %v", q.Args)}
		}
		return gitResult{Err: parse(strings.NewReader(first + "\x00"))}
	}}
	for _, tc := range []struct {
		q    Query
		ids  []string
		kind string
	}{
		{Query{Tips: scope.Tips}, ids[:1], "提交信息"},
		{scope, []string{first, first + "\n--all"}, "作者"},
		{scope, ids[:1], "文件路径"},
		{scope, ids[:1], "代码变更"},
		{scope, ids[:1], "日期范围"},
	} {
		before := calls
		got, err := r.MatchTerms(ctx, tc.q, tc.ids, []HistoryTerm{{Kind: tc.kind, Text: "..2025-01-01"}})
		if err != nil || len(got) == 0 || calls != before+1 {
			t.Fatalf("%s: calls=%d got=%d err=%v", tc.kind, calls-before, len(got), err)
		}
	}
}

func TestFilteredLocateEmptyScope(t *testing.T) {
	tip := strings.Repeat("a", 40)
	scope := Query{Tips: []string{tip}, Path: "file"}
	binding := NewBinding(Executor{})
	calls := 0
	binding.runner = fakeGitRunner{stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
		calls++
		if q.Input != nil || !slices.Contains(q.Args, tip) || !slices.Contains(q.Args, "--max-count=0") || !slices.Contains(q.Args, "--extended-regexp") {
			return gitResult{Err: fmt.Errorf("unexpected empty scope request: %v", q.Args)}
		}
		return gitResult{Err: parse(strings.NewReader(""))}
	}}
	ctx := WithBinding(t.Context(), binding)
	for _, re := range []bool{false, true} {
		got, err := (&Repo{}).MatchTerms(ctx, scope, nil, []HistoryTerm{{Kind: "提交", Text: "needle", Regexp: re}})
		if err != nil || got != nil || (!re && calls != 0) || (re && calls != 1) {
			t.Fatal("empty scope", re, calls, got, err)
		}
	}
}

func TestFilteredLocateDiscardsPartialMatches(t *testing.T) {
	first, second := strings.Repeat("a", 40), strings.Repeat("b", 40)
	scope := Query{Tips: []string{second}, Path: "file"}
	failure := errors.New("identity read failed")
	binding := NewBinding(Executor{})
	started, stopped := make(chan struct{}), make(chan struct{})
	binding.runner = fakeGitRunner{
		run: func(context.Context, gitQuery) gitResult { return gitResult{} },
		stream: func(ctx context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
			switch {
			case q.Input == nil:
				return gitResult{Err: errors.New("retried full history")}
			case slices.Contains(q.Args, "--grep=needle"):
				return gitResult{Err: parse(strings.NewReader(first + "\x00"))}
			case slices.Contains(q.Args, "--author=needle"):
				select {
				case <-started:
					return gitResult{Err: failure}
				case <-ctx.Done():
					return gitResult{Err: ctx.Err()}
				}
			case slices.Contains(q.Args, "--committer=needle"):
				close(started)
				<-ctx.Done()
				close(stopped)
				return gitResult{Err: ctx.Err()}
			}
			return gitResult{Err: fmt.Errorf("unexpected command: %v", q.Args)}
		},
	}
	ctx := WithBinding(t.Context(), binding)
	got, err := (&Repo{}).MatchTerms(ctx, scope, []string{first, second}, []HistoryTerm{{Kind: "提交", Text: "needle"}})
	if got != nil || !errors.Is(err, failure) {
		t.Fatal("failed search published partial matches or lost failure", got, err)
	}
	select {
	case <-stopped:
	default:
		t.Fatal("returned before other identity reader stopped")
	}
}

func TestFilteredLocateBatchesKeepOneScope(t *testing.T) {
	ids := make([]string, historyLocateBatchSize+5)
	for i := range ids {
		ids[i] = fmt.Sprintf("%064x", i+1)
	}
	scope := Query{Tips: []string{strings.Repeat("f", 64)}, Text: "filtered"}
	binding := NewBinding(Executor{})
	var mu sync.Mutex
	var calls [4]int
	var deadline time.Time
	refs := 0
	binding.runner = fakeGitRunner{
		run: func(_ context.Context, q gitQuery) gitResult {
			refs++
			if q.Operation != "for-each-ref" {
				return gitResult{Err: fmt.Errorf("unexpected %s", q.Operation)}
			}
			return gitResult{Output: []byte("refs/heads/2020-01\x00" + ids[len(ids)-1] + "\x00\x00commit\x00\x001\x00\n")}
		},
		stream: func(ctx context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
			if q.Input == nil || !slices.Contains(q.Args, "--no-walk=unsorted") || slices.Contains(q.Args, scope.Tips[0]) {
				return gitResult{Err: fmt.Errorf("widened traversal: %v", q.Args)}
			}
			kind := 3 // dates
			for i, flag := range []string{"--grep=", "--author=", "--committer="} {
				if slices.Contains(q.Args, flag+"2020-01") {
					kind = i
				}
			}
			mu.Lock()
			until, ok := ctx.Deadline()
			if !ok || !deadline.IsZero() && !deadline.Equal(until) {
				mu.Unlock()
				return gitResult{Err: errors.New("batches must share one deadline")}
			}
			deadline = until
			from := calls[kind] * historyLocateBatchSize
			calls[kind]++
			mu.Unlock()
			body, err := io.ReadAll(q.Input)
			batch := strings.Fields(string(body))
			if err != nil || from >= len(ids) || !slices.Equal(batch, ids[from:min(from+historyLocateBatchSize, len(ids))]) {
				return gitResult{Err: fmt.Errorf("incorrect batch for field %d at %d", kind, from)}
			}
			row := batch[kind]
			if kind == 3 {
				row += "\t2020-01-01\t2020-01-01\t1\t2"
			}
			return gitResult{Err: parse(strings.NewReader(row + "\x00"))}
		},
	}
	ctx := WithBinding(t.Context(), binding)
	got, err := (&Repo{}).MatchTerms(ctx, scope, ids, []HistoryTerm{{Kind: "提交", Text: "2020-01"}})
	want := slices.Concat(ids[:4], ids[historyLocateBatchSize:])
	if err != nil || !slices.Equal(got, want) || refs != 1 || calls != [4]int{2, 2, 2, 2} {
		t.Fatalf("hits=%d refs=%d batches=%v err=%v", len(got), refs, calls, err)
	}
}

func TestFilteredLocateStopsBetweenBatches(t *testing.T) {
	id := strings.Repeat("a", 40)
	scope := Query{Tips: []string{id}, Text: "scope"}
	ids := slices.Repeat([]string{id}, 2*historyLocateBatchSize+1)
	for _, stop := range []error{context.Canceled, errors.New("second read failed")} {
		ctx, cancel := context.WithCancel(t.Context())
		binding := NewBinding(Executor{})
		calls := 0
		binding.runner = fakeGitRunner{stream: func(ctx context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
			calls++
			if calls == 2 {
				if stop != context.Canceled {
					return gitResult{Err: stop}
				}
				cancel()
			}
			return gitResult{Err: parse(strings.NewReader(id + "\x00"))}
		}}
		got, err := (&Repo{}).MatchTerms(WithBinding(ctx, binding), scope, ids, []HistoryTerm{{Kind: "提交信息", Text: "needle"}})
		cancel()
		if calls != 2 || !errors.Is(err, stop) || got != nil {
			t.Fatal("published partial matches or started another batch", len(got), err, calls)
		}
	}
}
