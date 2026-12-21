package gitread

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestMatchTermsNegatedTailAndOrder(t *testing.T) {
	for _, n := range []int{0, 1, 63, 64, 65, 127, 128, 129, 4097} {
		ids := make([]string, n)
		for i := range ids {
			ids[i] = fmt.Sprintf("%040x", n-i)
		}
		for _, query := range []string{"0", "f$", "Z"} {
			// Group negation flips every bit, including any unused bits
			// in the last word. Only IDs in the original scope may escape.
			terms := []HistoryTerm{{Kind: "提交 ID", Text: query, Regexp: true, Open: "!", Close: 1}}
			got, err := (&Repo{}).MatchTerms(context.Background(), Query{}, ids, terms)
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			for _, id := range ids {
				if query == "Z" || query == "f$" && id[len(id)-1] != 'f' {
					want = append(want, id)
				}
			}
			if !slices.Equal(got, want) || len(got) == 0 && got != nil || cap(got) != len(got) {
				t.Fatalf("n=%d NOT %q: got %d hits, want %d in traversal order", n, query, len(got), len(want))
			}
		}
	}
}

func TestMatchTermsIDLiteralAndRegexp(t *testing.T) {
	ids := []string{
		strings.Repeat("af", 20), strings.Repeat("bc", 32), strings.Repeat("A", 40),
		"Af", "Key", "a.b", "abc", "abc\xff",
	}
	for _, query := range []string{"AF", "a", "Bc", "a.b", "K", "A+", "^[ab]+$", "�"} {
		for _, useRegexp := range []bool{false, true} {
			text := query
			if !useRegexp {
				text = regexp.QuoteMeta(text)
			}
			pattern := regexp.MustCompile("(?i)" + text)
			var want []string
			for _, id := range ids {
				if pattern.MatchString(id) {
					want = append(want, id)
				}
			}
			terms := []HistoryTerm{{Kind: "提交 ID", Text: query, Regexp: useRegexp}}
			got, err := (&Repo{}).MatchTerms(t.Context(), Query{}, ids, terms)
			if err != nil || !slices.Equal(got, want) {
				t.Fatalf("query=%q regexp=%v: got %q, %v, want %q", query, useRegexp, got, err, want)
			}
		}
	}
}

func BenchmarkHistoryMatchTerms(b *testing.B) {
	ids := make([]string, 78000)
	for i := range ids {
		ids[i] = fmt.Sprintf("%040x", i+1)
	}
	for _, q := range []string{"0", "abc", "missing"} {
		b.Run(q, func(b *testing.B) {
			terms := []HistoryTerm{{Kind: "提交 ID", Text: q}}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := (&Repo{}).MatchTerms(b.Context(), Query{}, ids, terms); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
