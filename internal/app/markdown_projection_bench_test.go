package app

import (
	"strconv"
	"testing"
	"xggit/internal/filecontent"
)

// Exercise just the projection path, without layout, parsing or Git I/O.
func BenchmarkMarkdownProjection(b *testing.B) {
	a := navFixture()
	p := a.current().current()
	installMarkdownViewFixture(p)
	for _, n := range []int{0, 1000} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			doc := &filecontent.Outline{Source: "# Overview"}
			for i := range n {
				doc.Headings = append(doc.Headings, filecontent.Heading{Title: "Heading", Level: 2, Start: i})
				if i%4 == 0 {
					doc.Blocks = append(doc.Blocks, filecontent.CodeBlock{Index: i, Key: strconv.Itoa(i), Language: "go"})
				}
			}
			p.fileBody = p.fileBody.WithOutline(newMarkdownTOC(doc))
			if a.markdownProjection(p).HeadingCount() != n {
				b.Fatal("missing headings")
			}
			b.ReportAllocs()
			for b.Loop() {
				_ = a.markdownProjection(p)
			}
		})
	}
}

func BenchmarkTextLifetime(b *testing.B) {
	a := navFixture()
	key := pageFocusKey(a.current().current(), "toc")
	if a.textLifetime(key) == "" {
		b.Fatal(key)
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = a.textLifetime(key)
	}
}
