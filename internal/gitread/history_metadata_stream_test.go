package gitread

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func metadataRunner(raw string, small bool) *Binding {
	binding := NewBinding(Executor{})
	binding.runner = fakeGitRunner{
		run: func(_ context.Context, q gitQuery) gitResult {
			if q.Operation != "for-each-ref" {
				return gitResult{Err: fmt.Errorf("unexpected %s", q.Operation)}
			}
			return gitResult{}
		},
		stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
			if q.Operation != "log" {
				return gitResult{Err: fmt.Errorf("unexpected %s", q.Operation)}
			}
			var in io.Reader = strings.NewReader(raw)
			if small {
				in = iotest.OneByteReader(in)
			}
			return gitResult{Err: parse(in)}
		},
	}
	return binding
}

func TestMessageHistoryDiscardsPrefixOnTruncatedCommit(t *testing.T) {
	id := strings.Repeat("a", 40)
	record := strings.Join([]string{id, "", "author", "a@example.test", "1", "name", "1", "a@example.test", "match", ""}, "\x00")
	q := Query{Kind: "提交信息", Text: "match", Tips: []string{id}, Limit: 1}
	repo := &Repo{}
	good := WithBinding(t.Context(), metadataRunner(record, true))
	if rows, index, err := repo.MessageHistory(good, q, "", 1); err != nil || len(rows) != 1 || index.Len() != 1 {
		t.Fatal("incomplete fixture", err)
	}
	for _, stamp := range []string{"prefix", ""} {
		ctx := WithBinding(t.Context(), metadataRunner(record+id+"\x00truncated", true))
		if rows, index, err := repo.MessageHistory(ctx, q, stamp, 1); err == nil || rows != nil || index != nil {
			t.Fatal("partial message history escaped", stamp, rows, index, err)
		}
	}
}

func TestHistoryMetadataStreamMatchesFields(t *testing.T) {
	a, b := strings.Repeat("a", 40), strings.Repeat("d", 64)
	first := " \u2002" + a + "\t1997-01-02\t1997-03-04\t-86400\t946684800 \x00"
	second := b + "\t2004-06-03\t1997-03-04\t1675256400\t1676256400\x00"
	ctx := WithBinding(t.Context(), metadataRunner(first+second, true))
	for _, tc := range []struct {
		text  string
		regex bool
		want  []string
	}{
		{"1997-01-02", false, []string{a}},
		{"1997-03-04", false, []string{a, b}},
		{"2004-06-03", false, []string{b}},
		{"^" + Short(b) + "$", true, []string{b}},
		{"^" + a + "$", true, []string{a}},
		{strings.ToUpper(a[:13]), false, []string{a}},
		{"^" + time.Unix(-86400, 0).Local().Format(time.DateOnly) + "$", true, []string{a}},
		{time.Unix(946684800, 0).Local().Format(time.DateOnly), false, []string{a}},
		{"no result", false, nil},
	} {
		got := map[string]bool{}
		want := map[string]bool{}
		for _, id := range tc.want {
			want[id] = true
		}
		err := (&Repo{}).matchHistoryMetadata(ctx, &Query{}, Query{Text: tc.text, Regexp: tc.regex}, got, historyIDList{ids: []string{a, b}})
		if err != nil || !maps.Equal(got, want) {
			t.Fatal(tc.text, got, err)
		}
	}
}

func TestHistoryMetadataValidatesEvenOnEarlierMatch(t *testing.T) {
	id := strings.Repeat("a", 38) + "00"
	for _, raw := range []string{
		id + "\tx\ty\t1", id + "\tx\ty\t1\t2\t3", id + "\tx\ty\t1\tbad", id + "\tx\ty\tx\t3",
		id + "\tx\ty\t1\t9223372036854775808", strings.ToUpper(id) + "\tx\ty\t1\t2",
	} {
		got := map[string]bool{}
		ctx := WithBinding(t.Context(), metadataRunner(raw+"\x00", true))
		if err := (&Repo{}).matchHistoryMetadata(ctx, &Query{}, Query{Text: "00"}, got, historyIDList{ids: []string{id}}); err == nil || len(got) != 0 {
			t.Fatal("malformed row", raw, err, got)
		}
	}
	ctx, cancel := context.WithCancel(WithBinding(t.Context(), metadataRunner(id+"\tx\ty\t1\t2\x00", true)))
	cancel()
	if err := (&Repo{}).matchHistoryMetadata(ctx, &Query{}, Query{Text: "00"}, map[string]bool{}, historyIDList{ids: []string{id}}); !errors.Is(err, context.Canceled) {
		t.Fatal("cancel", err)
	}
}

func BenchmarkHistoryMetadataStream(b *testing.B) {
	const count = 40_000
	var data strings.Builder
	for i := range count {
		fmt.Fprintf(&data, "%016x%024x\t2003-04-05\t2025-06-07\t1675256400\t1676256400\x00", uint64(i)*0x9e3779b97f4a7c15, i+1)
	}
	binding := metadataRunner(data.String(), false)
	for _, tc := range []struct {
		name, text string
		rx         bool
		want       int
	}{
		// Force a scan even for a word that cannot occur in an ID or date.
		{"absent", "fix", true, 0},
		{"dates", "2025-06-07", false, count},
		{"short", "^.{9}$", true, count},
		{"rare", "^1[0-9a-f]{39}$", true, -1},
	} {
		b.Run(tc.name, func(b *testing.B) {
			ctx := WithBinding(b.Context(), binding)
			q := Query{Text: tc.text, Regexp: tc.rx}
			r := &Repo{}
			b.ReportAllocs()
			for b.Loop() {
				got := map[string]bool{}
				if err := r.matchHistoryMetadata(ctx, &Query{}, q, got, historyIDList{}); err != nil || tc.want >= 0 && len(got) != tc.want {
					b.Fatal(len(got), err)
				}
			}
		})
	}
}

func TestHistoryMetadataLiteralScopeAndFallback(t *testing.T) {
	id := strings.Repeat("a", 31) + "c0decaf01"
	other := strings.Repeat("b", 64)
	r := &Repo{Head: other}
	for _, tc := range []struct {
		text       string
		regex, log bool
		want       string
	}{
		{"Fix", false, false, ""},
		{"a-b", false, false, ""},
		{"修复", false, false, ""},
		{"C0DECAF", false, false, id},
		{"HEAD", false, false, other},
		{"release", false, false, other},
		{"bbb", false, false, ""},
		{"2001", false, true, id},
		{"01-", false, true, id},
		{"^a{9}$", true, true, id},
		{"^nothing", true, true, ""},
	} {
		for _, base := range []*Query{nil, {}} {
			refs, logs := 0, 0
			b := NewBinding(Executor{})
			b.runner = fakeGitRunner{run: func(_ context.Context, q gitQuery) gitResult {
				refs++
				if q.Operation != "for-each-ref" {
					t.Fatal(q.Operation)
				}
				return gitResult{Output: []byte("refs/heads/release\x00" + other + "\x00\x00commit\x00\x001\x00\n")}
			}, stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
				logs++
				if (base == nil) != (q.Input != nil) {
					t.Fatal("wrong history traversal", tc)
				}
				if q.Input != nil {
					body, err := io.ReadAll(q.Input)
					if err != nil || string(body) != id+"\n" {
						t.Fatal("unexpected IDs", tc, err)
					}
				}
				return gitResult{Err: parse(strings.NewReader(id + "\t2001-01-02\t2002-04-05\t1\t2\x00"))}
			}}
			got := map[string]bool{}
			query := Query{Text: tc.text, Regexp: tc.regex}
			err := r.matchHistoryMetadata(WithBinding(t.Context(), b), base, query, got, historyIDList{ids: []string{id}})
			if err != nil || refs != 1 || logs > 1 || (logs == 1) != tc.log {
				t.Fatal(tc, refs, logs, err)
			}
			want := map[string]bool{}
			if tc.want != "" {
				want[tc.want] = true
			}
			if !maps.Equal(got, want) {
				t.Fatal(tc, got)
			}
		}
	}
	ctx, cancel := context.WithCancel(WithBinding(t.Context(), metadataRunner("", false)))
	cancel()
	for _, term := range []string{"C0DE", "absent"} {
		if err := r.matchHistoryMetadata(ctx, nil, Query{Text: term}, map[string]bool{}, historyIDList{ids: []string{id}}); !errors.Is(err, context.Canceled) {
			t.Fatal(term, err)
		}
	}
}

func TestCombinedHistoryRejectsPartialMatchesOnRefFailure(t *testing.T) {
	id := strings.Repeat("a", 40)
	failure := errors.New("refs unavailable")
	binding := NewBinding(Executor{})
	binding.runner = fakeGitRunner{
		stream: func(_ context.Context, q gitQuery, parse func(io.Reader) error) gitResult {
			if q.Operation != "log" {
				t.Errorf("unexpected traversal %s", q.Operation)
				return gitResult{Err: failure}
			}
			return gitResult{Err: parse(strings.NewReader(id + "\x00"))}
		},
		run: func(_ context.Context, q gitQuery) gitResult {
			if q.Operation != "for-each-ref" {
				t.Fatalf("unexpected read %s", q.Operation)
			}
			return gitResult{Err: failure}
		},
	}
	// A commit matched the earlier traversals. A failed reference lookup
	// must still fail the combined query instead of returning a partial index.
	query := Query{Tips: []string{id}, Kind: "提交", Text: "needle"}
	got, err := (&Repo{Head: id}).HistoryIndex(WithBinding(t.Context(), binding), query)
	if got != nil || !errors.Is(err, failure) {
		t.Fatalf("got index %v and error %v", got, err)
	}
	// The loaded-history path fans out by author and committer. A failed
	// metadata read must stop both workers without publishing their matches.
	wanted := map[string]bool{}
	err = (&Repo{Head: id}).addListedMetadata(WithBinding(t.Context(), binding), query, historyIDList{ids: []string{id}}, wanted)
	if !errors.Is(err, failure) || len(wanted) != 0 {
		t.Fatalf("loaded search leaked a partial match %v on failure %v", wanted, err)
	}
}
