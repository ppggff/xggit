package app

import (
	"bytes"
	"encoding/json"
	"unicode/utf8"
)

// Only the presentation is bounded: command/API data and the copy action keep
// the complete JSON. This prefix is explicitly labeled as a preview, not JSON.
const commandPreviewBytes = 64 << 10

func commandJSONPreview(data []byte) []byte {
	var out bytes.Buffer
	quoted, escaped, depth := false, false, 0
	newline := func() {
		out.WriteByte('\n')
		for range min(depth, 16) {
			out.WriteString("  ")
		}
	}
	for _, c := range data {
		if out.Len() >= commandPreviewBytes {
			break
		}
		if quoted {
			out.WriteByte(c)
			if escaped {
				escaped = false
			} else if c == '\\' {
				escaped = true
			} else if c == '"' {
				quoted = false
			}
			continue
		}
		switch c {
		case '"':
			quoted = true
			out.WriteByte(c)
		case '{', '[':
			out.WriteByte(c)
			depth++
			newline()
		case '}', ']':
			depth = max(0, depth-1)
			newline()
			out.WriteByte(c)
		case ',':
			out.WriteByte(c)
			newline()
		case ':':
			out.WriteString(": ")
		default:
			out.WriteByte(c)
		}
	}
	b := out.Bytes()
	if len(b) > commandPreviewBytes {
		b = b[:commandPreviewBytes]
	}
	for !utf8.Valid(b) {
		b = b[:len(b)-1]
	}
	return b
}

// commandOutputDocument prepares a immutable result document. Installing a saved
// output choice uses this same renderer without submitting a user command.
func commandOutputDocument(resultJSON string, expanded bool) *commandText {
	if expanded {
		var pretty bytes.Buffer
		_ = json.Indent(&pretty, []byte(resultJSON), "", "  ")
		return newCommandText("state.json", pretty.String())
	}
	return newCommandText("state-preview.txt", string(commandJSONPreview([]byte(resultJSON))))
}
