package gitread

import (
	"bytes"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash"
)

// VerifiedPatchBlob recovers the selected blob from a full-context text patch
// only when the bytes reproduce its Git object ID and bounded size.
func VerifiedPatchBlob(patch []byte, old bool, size int64, oid string) ([]byte, bool) {
	if size < 0 || size > MaxBlob {
		return nil, false
	}
	_, hunk, ok := bytes.Cut(patch, []byte("\n@@ "))
	if !ok {
		return nil, false
	}
	_, body, ok := bytes.Cut(hunk, []byte{'\n'})
	if !ok {
		return nil, false
	}
	raw := make([]byte, 0, int(size))
	for len(body) > 0 {
		end := bytes.IndexByte(body, '\n')
		if end < 1 {
			return nil, false
		}
		line := body[:end+1]
		body = body[end+1:]
		switch line[0] {
		case '-':
			if !old {
				continue
			}
		case '+':
			if old {
				continue
			}
		case ' ':
		default:
			return nil, false
		}
		if len(line)-1 > int(size)-len(raw) {
			return nil, false
		}
		raw = append(raw, line[1:]...)
	}
	if int64(len(raw)) != size {
		return nil, false
	}
	var dig hash.Hash
	switch len(oid) {
	case sha1.Size * 2:
		dig = sha1.New()
	case sha256.Size * 2:
		dig = sha256.New()
	default:
		return nil, false
	}
	fmt.Fprintf(dig, "blob %d\x00", size)
	dig.Write(raw)
	if hex.EncodeToString(dig.Sum(nil)) != oid {
		return nil, false
	}
	return raw, true
}
