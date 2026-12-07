package blameread

import (
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/gitread"
)

// Tokenize in file order once on the reading worker, retaining multiline state.
func Tokens(path string, lines []gitread.BlameLine) [][]editor.Token {
	lang := editor.LanguageFor(path)
	if lang == nil || lang.Tokenizer == nil {
		return nil
	}
	total := 0
	for _, line := range lines {
		total += len(line.Text)
		if total > 2<<20 || len(line.Text) > 64<<10 {
			return nil
		}
	}
	out := make([][]editor.Token, len(lines))
	state := uint64(0)
	for i, line := range lines {
		out[i], state = lang.Tokenizer.Tokenize(line.Text, state, nil)
	}
	return out
}
