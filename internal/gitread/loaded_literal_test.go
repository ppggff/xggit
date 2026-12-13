package gitread

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

func TestLoadedLiteralMatchesOriginalRegexp(t *testing.T) {
	terms := []string{"", "fix", "FIx", "xyz", "[a]", "a.a", " a", "\\", "K", "S", "abcab", "ababac", "AaAaBa", "12345", "123修复", "修复Fix", "İ", "K", "ß", "�", "a�z", "X\nY", "\x00", "\x7f", "\xff", strings.Repeat("a", 70) + "b"}
	for i := range 128 {
		terms = append(terms, string(byte(i)))
	}
	texts := []string{"", "fix a problem\nFiX", "the quick brown fox", "sSſkKK", "İi", "a.a", "A[A]", "a\xffz", "�", "a�Z", "ababaBabAC", "abaabcaBCab", strings.Repeat("A", 9000) + "B"}
	for _, q := range terms {
		old := loadedLiteralPattern(q)
		f := loadedLiteral(q)
		if (old == nil) != (f == nil) {
			t.Fatalf("eligibility changed for %q", q)
		}
		if old == nil {
			continue
		}
		for _, s := range append(texts, q, strings.ToUpper(q), "x"+q+"y") {
			if f(s) != old.MatchString(s) {
				t.Fatalf("different match for %q in %q", q, s)
			}
		}
	}
}

func TestLoadedLiteralOverlappingPrefixes(t *testing.T) {
	rnd := rand.New(rand.NewPCG(4, 17))
	random := func(n int) string {
		const alphabet = "aaAaBBb[]*.zZ! "
		buf := make([]byte, n)
		for i := range buf {
			buf[i] = alphabet[rnd.IntN(len(alphabet))]
		}
		return string(buf)
	}
	for i := range 2000 {
		text := random(10 + rnd.IntN(200))
		word := random(1 + rnd.IntN(95))
		if i%2 == 0 {
			start := rnd.IntN(len(text))
			word = strings.ToUpper(text[start : start+1+rnd.IntN(len(text)-start)])
		}
		match := loadedLiteral(word)
		if match == nil || match(text) != strings.Contains(strings.ToLower(text), strings.ToLower(word)) {
			t.Fatal(text, word)
		}
	}
}

func TestLoadedMessageLiteralMatchesGit(t *testing.T) {
	d, g := fixture(t)
	for i, body := range []string{"First Fix\n\nanother line", "abABAbac", "修复Fix", "only [a]", "Kilo \u212a", "prefix " + strings.Repeat("A", 128) + "b", "one\ntwo", "no occurrence"} {
		write(t, d, "file", fmt.Sprint(i))
		g("add", ".")
		g("commit", "-qm", body)
	}
	ctx := t.Context()
	repo, err := Open(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	base := Query{Tips: []string{repo.Head}}
	rows, idx, err := repo.FullBranchHistory(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{"fix", "FIX", "another LINE", "[a]", "BabAc", "修复", "K", "F", "Xx", strings.Repeat("a", 70) + "B", "one", "no occurrence"} {
		q := base
		q.Text = word
		q.Kind = "提交信息"
		want, err := repo.HistoryIndex(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		got, h, err := repo.FilterLoadedHistory(ctx, q, idx, rows, -1)
		if err != nil || h == nil || !slices.Equal(h.ids, want.ids) || len(got) != want.Len() {
			t.Fatal("different results", word, err)
		}
		for i, c := range got {
			if c.OID != want.ids[i] {
				t.Fatal("wrong order", word, i)
			}
		}
	}
}

func BenchmarkLoadedMessageFilter(b *testing.B) {
	const count = 16_384
	ctx := b.Context()
	r := &Repo{}
	h := r.newHistoryIndex(ctx, Query{})
	rows := make([]Commit, count)
	for i := range rows {
		id := fmt.Sprintf("%040x", i+1)
		h.ids = append(h.ids, id)
		subject := "Use the available index when reading history"
		if i%8 == 0 {
			subject = "Fix a missing cache entry"
		}
		if i%20 == 1 {
			subject = "修复历史缓存"
		}
		rows[i] = Commit{OID: id, Message: subject + "\n\n" + strings.Repeat("Metadata is read from the selected snapshot, even across several pages.\n", 4)}
	}
	for _, tc := range []struct {
		name, query string
		n           int
	}{
		{"ascii", "fIx", 2048},
		{"miss", "unmatched term", 0},
		{"mixed", "修复", 820},
		{"single", "e", count},
		{"long", strings.Repeat("selection", 9), 0},
	} {
		b.Run(tc.name, func(b *testing.B) {
			q := Query{Kind: "提交信息", Text: tc.query}
			b.ReportAllocs()
			for b.Loop() {
				result, index, err := r.FilterLoadedHistory(ctx, q, h, rows, -1)
				if err != nil || index == nil || index.Len() != tc.n || len(result) != tc.n {
					b.Fatal(len(result), err)
				}
			}
		})
	}
}
