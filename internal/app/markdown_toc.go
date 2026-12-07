package app

import "github.com/egoist/mygo/ui/markdown/parser"

type tocHeading struct {
	title        string
	level, start int
}
type markdownScroll struct{ X, Y float32 }
type markdownCodeBlock struct {
	Index, Bytes  int
	Key, Language string
	Open          bool
}
type markdownTOC struct {
	source         string
	blocks         []markdownCodeBlock
	inputInstance  uint64
	headings       []tocHeading
	diagrams       []UIMarkdownDiagram
	open           bool
	filter         string
	target         int
	scroll         markdownScroll
	restoreVersion uint64
}

func newMarkdownTOC(source string) *markdownTOC {
	d := parser.New(parser.Default)
	d.Set(source)
	toc := &markdownTOC{source: source, target: -1, inputInstance: historyCommandIdentity.Add(1)}
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		if b.Kind == parser.CodeBlock {
			toc.blocks = append(toc.blocks, markdownCodeBlock{Index: i, Bytes: len(d.Lines(i)), Key: clipboardKey(d.Lines(i)), Language: b.Language(), Open: b.Open})
		}
		if b.Kind == parser.CodeBlock && b.Language() == "mermaid" && !b.Open {
			toc.diagrams = append(toc.diagrams, UIMarkdownDiagram{Index: i, Bytes: len(d.Lines(i)), Key: clipboardKey(d.Lines(i))})
		}
		if b.Kind == parser.Heading && b.Parent == 0 {
			toc.headings = append(toc.headings, tocHeading{parser.PlainText(d.Inlines(i)), b.Level, b.Start})
		}
	}
	return toc
}
