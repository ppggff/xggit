package filecontent

import "github.com/egoist/mygo/ui/markdown/parser"

type Heading struct {
	Title        string
	Level, Start int
}

type CodeBlock struct {
	Index, Bytes  int
	Key, Language string
	Open          bool
}

// Outline is what a Markdown source contains. Diagrams are the closed blocks
// that can be drawn.
type Outline struct {
	Source   string
	Headings []Heading
	Blocks   []CodeBlock
	Diagrams []CodeBlock
}

// NewOutline parses the source. The key names the text of a block to commands.
func NewOutline(source string, key func(string) string) *Outline {
	d := parser.New(parser.Default)
	d.Set(source)
	out := &Outline{Source: source}
	for i := 1; i < d.Len(); i++ {
		b := d.Block(i)
		if b.Kind == parser.CodeBlock {
			block := CodeBlock{Index: i, Bytes: len(d.Lines(i)), Key: key(d.Lines(i)), Language: b.Language(), Open: b.Open}
			out.Blocks = append(out.Blocks, block)
			if block.Language == "mermaid" && !block.Open {
				out.Diagrams = append(out.Diagrams, block)
			}
		}
		if b.Kind == parser.Heading && b.Parent == 0 {
			out.Headings = append(out.Headings, Heading{parser.PlainText(d.Inlines(i)), b.Level, b.Start})
		}
	}
	return out
}
