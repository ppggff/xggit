package workspace

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"io"
	"sync"
	"xggit/internal/workspacesnapshot"
)

// Recycle encoder scratch only. Every output has independent storage,
// and the pool never stores a list or page between calls.
type trailEncoder struct {
	encoder *jsontext.Encoder
	options jsonv2.Options
	out     snapshotOutput
	list    []string
	wire    []byte
	large   bool
}

var trailEncoders = sync.Pool{New: func() any {
	t := new(trailEncoder)
	t.encoder = jsontext.NewEncoder(io.Discard)
	t.options = jsonv2.WithMarshalers(jsonv2.MarshalToFunc(t.strings))
	return t
}}

// Write tracks unusually large tokens. Keep only bounded scratch space,
// even when a workspace contains an exceptionally long one-off field.
func (t *trailEncoder) Write(data []byte) (int, error) {
	if len(data) > 256<<10 {
		t.large = true
	}
	return t.out.Write(data)
}
func (t *trailEncoder) strings(e *jsontext.Encoder, v *[]string) error {
	ids := *v
	if len(ids) > 0 && len(ids) == len(t.list) && &ids[0] == &t.list[0] {
		return e.WriteValue(t.wire)
	}
	return writeLongList(e, v)
}

func (t *trailEncoder) prepare(ids []string) bool {
	// Keep a fixed ceiling for one encoded list. Long names,
	// invalid UTF-8 and oversized arrays retain the ordinary token path.
	const maxList = 96 << 10
	if cap(t.wire) == 0 {
		t.wire = make([]byte, 0, maxList)
	}
	b := append(t.wire[:0], '[')
	for i, id := range ids {
		// A byte can require up to six JSON escape bytes.
		if len(id) > 128 || len(b)+6*len(id)+4 > maxList {
			return false
		}
		if i > 0 {
			b = append(b, ',')
		}
		var err error
		b, err = jsontext.AppendQuote(b, id)
		if err != nil {
			return false
		}
	}
	t.wire = append(b, ']')
	return true
}
func (t *trailEncoder) encode(size int, wire workspacesnapshot.State, ids []string) ([]byte, error) {
	t.list, t.out = ids, make(snapshotOutput, 0, size)
	t.encoder.Reset(t, json.DefaultOptionsV1(), t.options)
	err := jsonv2.MarshalEncode(t.encoder, wire)
	out := t.out
	t.encoder.Reset(io.Discard)
	t.list, t.out = nil, nil
	t.wire = t.wire[:0]
	if err != nil {
		return nil, err
	}
	if !t.large {
		trailEncoders.Put(t)
	}
	// The streaming encoder appends a top-level newline. The V2
	// checkpoint was always the JSON value alone.
	return bytes.TrimSuffix(out, []byte("\n")), nil
}
