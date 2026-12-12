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
		err := (&Repo{}).matchHistoryMetadata(ctx, Query{}, Query{Text: tc.text, Regexp: tc.regex}, got)
		if err != nil || !maps.Equal(got, want) {
			t.Fatal(tc.text, got, err)
		}
	}
}

func TestHistoryMetadataValidatesEvenOnEarlierMatch(t *testing.T) {
	id := strings.Repeat("a", 40)
	for _, raw := range []string{
		id + "\tx\ty\t1", id + "\tx\ty\t1\t2\t3", id + "\tx\ty\t1\tbad", id + "\tx\ty\tx\t3",
		id + "\tx\ty\t1\t9223372036854775808", strings.ToUpper(id) + "\tx\ty\t1\t2",
	} {
		got := map[string]bool{}
		ctx := WithBinding(t.Context(), metadataRunner(raw+"\x00", true))
		if err := (&Repo{}).matchHistoryMetadata(ctx, Query{}, Query{Text: "a"}, got); err == nil || len(got) != 0 {
			t.Fatal("malformed row", raw, err, got)
		}
	}
	ctx, cancel := context.WithCancel(WithBinding(t.Context(), metadataRunner(id+"\tx\ty\t1\t2\x00", true)))
	cancel()
	if err := (&Repo{}).matchHistoryMetadata(ctx, Query{}, Query{Text: "a"}, map[string]bool{}); !errors.Is(err, context.Canceled) {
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
		{"absent", "fix", false, 0},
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
				if err := r.matchHistoryMetadata(ctx, Query{}, q, got); err != nil || tc.want >= 0 && len(got) != tc.want {
					b.Fatal(len(got), err)
				}
			}
		})
	}
}
