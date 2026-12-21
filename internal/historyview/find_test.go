package historyview

import (
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"
)

func TestHistoryFindLiteralMatchesHighlight(t *testing.T) {
	check := func(query string, texts ...string) {
		t.Helper()
		f := NewFindMatcher(query)
		re, err := regexp.Compile("(?i)" + regexp.QuoteMeta(query))
		for _, text := range texts {
			want := query != "" && err == nil && re.MatchString(text)
			if got := f.Matches(text, "", "", ""); got != want {
				t.Fatalf("query %q, text %q: got %t, want %t", query, text, got, want)
			}
		}
	}
	for _, q := range []string{"", "A", "az", "9", "@", "[Z^", "@a", "a_Z!", "A.b*", "4eF", "K", "s", "keYS", "aSK", "ſ", "K", "σ", "µ", "中文", "�", "\xff"} {
		check(q, "", q, strings.ToUpper(q), strings.ToLower(q), "中文 Keyſ", "KeYS", "aſK", "ASK", "xA.b*!", "4Ef", "{z~", "`A", "ςΣ", "μ", "\xff\xfeA", "az\x00")
	}
	for _, n := range []int{1, 2, 15, 16, 31, 32, 33, 63, 64, 65, 128, 257, 1024} {
		q := strings.Repeat("a", n-1) + "K"
		left := strings.Repeat("A", 2048)
		check(q, left, left+"k", left+"K", left+"b"+"K", strings.ToLower(q[:n-1]))
	}
	// Also try failed and partial matches, overlap, invalid UTF-8, and
	// punctuation that differs by the same bit as ASCII letter case.
	rng := rand.New(rand.NewPCG(17, 42))
	alphabet := []string{"a", "A", "@", "`", "[", "{", "k", "K", "s", "S", "K", "ſ", "Σ", "中", "\xfe", "\x00"}
	word := func(length int) string {
		var s strings.Builder
		for range length {
			s.WriteString(alphabet[rng.IntN(len(alphabet))])
		}
		return s.String()
	}
	for range 1000 {
		q := word(1 + rng.IntN(8))
		left, right := word(rng.IntN(100)), word(rng.IntN(30))
		check(q, left, left+strings.ToUpper(q)+right, left+strings.ToLower(q))
	}
}

func TestHistoryFindASCIIFieldsDoNotAllocate(t *testing.T) {
	message := strings.Repeat("Improve tracking of workspace annotations.\n", 128)
	const author, committer, id = "Example Author", "Other Committer", "abcdef0123456789"
	for _, tc := range []struct {
		query string
		want  bool
	}{{"missing", false}, {"TRACKING", true}, {"author", true}, {"cOMMittEr", true}, {"DEF0", true}, {"[", false}} {
		m := NewFindMatcher(tc.query)
		var got bool
		allocs := testing.AllocsPerRun(100, func() {
			got = m.Matches(message, author, committer, id)
		})
		if got != tc.want || allocs != 0 {
			t.Errorf("%q: matched %v, want %v, %.1f allocations per row", tc.query, got, tc.want, allocs)
		}
	}
}

func TestHistoryFindOverlappingPrefixes(t *testing.T) {
	for n := 3; n <= 65; n++ {
		q := strings.Repeat("a", n-2) + "ba"
		f := NewFindMatcher(q)
		pattern := regexp.MustCompile("(?i)" + q)
		for _, run := range []string{"A", "a", "Aa", "aAa中"} {
			prefix := strings.Repeat(run, 120)
			for _, text := range []string{prefix, prefix + "BA", prefix + "!" + strings.ToUpper(q), strings.ToUpper(q) + prefix} {
				if f.Matches(text, "", "", "") != pattern.MatchString(text) {
					t.Fatalf("length %d, run %q, text %q", n, run, text)
				}
			}
		}
	}
	f := NewFindMatcher(strings.Repeat("a", 62) + "[a")
	text := strings.Repeat("A", 1024) + "{A"
	if allocs := testing.AllocsPerRun(100, func() {
		if f.Matches(text, "", "", "") {
			t.Fatal("a punctuation byte was case-folded")
		}
	}); allocs != 0 {
		t.Fatalf("dense candidates allocated %.1f times", allocs)
	}
}

func BenchmarkHistoryFindMatcher(b *testing.B) {
	message := "Improve support for issue tracking\n\nResolves workspace annotations drift after refresh."
	for _, tc := range []struct{ name, query, text string }{
		{"miss", "missing-a", message},
		{"match", "issue", message},
		{"case", "ISSUE", message},
		{"single", "z", message},
		{"mixed", "storage", "修复输入框 " + message},
		{"unicode", "keyword", "中文 Keyword"},
		{"body", "missing", strings.Repeat(message, 64)},
		{"prefix", "aaaaaaaaaaaaaab", strings.Repeat("A", 1024)},
		{"overlap", strings.Repeat("a", 62) + "ba", strings.Repeat("a", 1024)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			f := NewFindMatcher(tc.query)
			b.ReportAllocs()
			for b.Loop() {
				f.matches(tc.text)
			}
		})
	}
}
