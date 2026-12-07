package blameread

import (
	"github.com/egoist/mygo/ui/editor"
	"testing"
	"xggit/internal/gitread"
)

func TestTokensRetainMultilineState(t *testing.T) {
	lines := []gitread.BlameLine{{Text: "/* comment"}, {Text: "func 中文 still comment"}, {Text: "*/"}, {Text: "func Value() string { return \"中文\" }"}}
	tokens := Tokens("demo.go", lines)
	if len(tokens) != len(lines) || len(tokens[1]) == 0 || tokens[1][0].Kind != editor.TokenComment {
		t.Fatal("multiline comment lost")
	}
	keyword := false
	for _, tok := range tokens[3] {
		if tok.Kind == editor.TokenKeyword {
			keyword = true
		}
	}
	if !keyword {
		t.Fatal("code following comment not highlighted")
	}
	if Tokens("unknown.extension", lines) != nil {
		t.Fatal("unsupported syntax should remain plain")
	}
	if Tokens("demo.go", []gitread.BlameLine{{Text: string(make([]byte, 64<<10+1))}}) != nil {
		t.Fatal("large input was tokenized")
	}
}
