package workspace

import (
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"xggit/internal/sessionstate"
	"xggit/internal/workspacesnapshot"
)

// Append streamed chunks without retaining the encoder's scratch storage.
type snapshotOutput []byte

func (out *snapshotOutput) Write(p []byte) (int, error) {
	*out = append(*out, p...)
	return len(p), nil
}

// Keep the V1 encoder's escaping and error handling. Emitting the tokens
// of long lists directly avoids the per-element reflection of a trail with
// many repeated queries. Short, empty and nil lists use the default path.
var stringLists = jsonv2.WithMarshalers(jsonv2.MarshalToFunc(writeLongList))

func writeLongList(e *jsontext.Encoder, values *[]string) error {
	if len(*values) < LargeVisitTips {
		return errors.ErrUnsupported
	}
	if err := e.WriteToken(jsontext.BeginArray); err != nil {
		return err
	}
	for _, item := range *values {
		if err := e.WriteToken(jsontext.String(item)); err != nil {
			return err
		}
	}
	return e.WriteToken(jsontext.EndArray)
}

// A snapshot can borrow large immutable lists for the duration of one
// encode. Cache at most one repeated array. An equal prefix with a
// different length, or an independent copy, must still encode separately.
func visitLists(s *workspacesnapshot.State) (long bool, repeated []string) {
	var first []string
	inspect := func(pages []workspacesnapshot.AppSavedPage) bool {
		for i := range pages {
			ids := pages[i].Query.Tips
			if len(ids) < LargeVisitTips {
				continue
			}
			long = true
			if len(ids) > 2048 {
				continue
			}
			if first == nil {
				first = ids
				continue
			}
			if len(first) == len(ids) && &first[0] == &ids[0] {
				return true
			}
		}
		return false
	}
	for i := range s.Sessions {
		if inspect(s.Sessions[i].Trail.Visits) {
			return true, first
		}
	}
	for _, session := range s.SourceReadings {
		if inspect(session.Trail.Visits) {
			return true, first
		}
	}
	return long, nil
}

// For large checkpoints, stream directly into a new buffer sized from the
// previous snapshot. Keep only the byte count across calls. V1 options retain
// the exact workspace v2 encoding, including map order and HTML escaping.
type SnapshotSize int

func (previous SnapshotSize) Streaming() bool { return previous >= 64<<10 }

func (previous SnapshotSize) Marshal(wire workspacesnapshot.State) ([]byte, error) {
	if !previous.Streaming() {
		return json.Marshal(wire)
	}
	// Leave room for small changes, such as adding a visit to a long trail.
	capacity := min(int(previous+previous/16), sessionstate.MaxBytes)
	long, ids := visitLists(&wire)
	if ids != nil {
		t := trailEncoders.Get().(*trailEncoder)
		if t.prepare(ids) {
			return t.encode(capacity, wire, ids)
		}
		trailEncoders.Put(t)
	}
	out := make(snapshotOutput, 0, capacity)
	var err error
	if long {
		err = jsonv2.MarshalWrite(&out, wire, json.DefaultOptionsV1(), stringLists)
	} else {
		err = jsonv2.MarshalWrite(&out, wire, json.DefaultOptionsV1())
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

func ReadSnapshot(data []byte) (workspacesnapshot.State, error) {
	var wire workspacesnapshot.State
	err := json.Unmarshal(data, &wire)
	return wire, err
}
