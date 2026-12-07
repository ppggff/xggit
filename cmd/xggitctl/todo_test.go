package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestTodoTextEscapesDisplayControls(t *testing.T) {
	data := json.RawMessage(`{
		"item": {"number":1,"title":"标题\u0001","body":"first\n\tsecond\u007f"},
		"items": [{"number":2,"title":"linked\u0080","note":"note\u0007","excerpt":"quote\nnext"}],
		"comments": [{"number":3,"author":{"name":"Author\u000b"},"body":"reply\rnext"}]
	}`)
	var out bytes.Buffer
	printTodo(&out, data)
	for _, want := range []string{"标题\\x01", "first\n\tsecond\\x7f", "linked\\x80", "note\\x07", "quote\nnext", "Author\\x0b", "reply\\x0dnext"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %q", want, out.String())
		}
	}
	for _, ch := range out.String() {
		if ch < ' ' && ch != '\t' && ch != '\n' || ch >= 0x7f && ch <= 0x9f {
			t.Errorf("unescaped control %U", ch)
		}
	}
}
