package palette

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"unicode/utf8"
	"xggit/internal/cmdkernel"
)

// Only the presentation is bounded: command/API data and the copy action keep
// the complete JSON. This prefix is explicitly labeled as a preview, not JSON.
const PreviewBytes = 64 << 10

func Preview(data []byte) []byte {
	var out bytes.Buffer
	quoted, escaped, depth := false, false, 0
	newline := func() {
		out.WriteByte('\n')
		for range min(depth, 16) {
			out.WriteString("  ")
		}
	}
	for _, c := range data {
		if out.Len() >= PreviewBytes {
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
	if len(b) > PreviewBytes {
		b = b[:PreviewBytes]
	}
	for !utf8.Valid(b) {
		b = b[:len(b)-1]
	}
	return b
}

// OutputDocument prepares an immutable result document. Installing a saved
// output choice uses this same renderer without submitting a user command.
func OutputDocument(resultJSON string, expanded bool) (string, string) {
	if expanded {
		var pretty bytes.Buffer
		_ = json.Indent(&pretty, []byte(resultJSON), "", "  ")
		return "state.json", pretty.String()
	}
	return "state-preview.txt", string(Preview([]byte(resultJSON)))
}

// WithResult keeps the full serialisation, even when the displayed prefix
// is limited. Unchanged content retains the same native document and reading.
func (p State) WithResult(data []byte) (State, bool) {
	limited := len(data) > PreviewBytes
	if !limited {
		var pretty bytes.Buffer
		_ = json.Indent(&pretty, data, "", "  ")
		if pretty.Len() <= PreviewBytes {
			data = pretty.Bytes()
		} else {
			limited = true
		}
	}
	text := string(data)
	if text != p.resultJSON {
		p.outputReading = nil
		p.resultJSON = text
		p.resultKey = fmt.Sprintf("%x", sha256.Sum256(data))
		p.outputExpanded = false
		p.outputLimited = limited

		return p, true
	}
	return p, false
}
func (p State) Document() (string, string) {
	if p.outputLimited {
		return OutputDocument(p.resultJSON, p.outputExpanded)
	}
	return "state.json", p.resultJSON
}
func (p State) OutputToken(run, identity string, loaded bool) string {
	if !loaded || p.resultKey == "" {
		return ""
	}
	return "output:" + cmdkernel.Key(struct {
		Run, Result, Buffer string
		Expanded            bool
	}{run, p.resultKey, identity, p.outputExpanded})
}
