package app

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"

	"xggit/internal/sessionstate"
	"xggit/internal/workspacesnapshot"
)

// workspaceState is an installation/capture model. Only the explicit wire DTO
// is encoded, so adding a runtime or SDK field cannot change workspace v2.
func (v workspaceState) MarshalJSON() ([]byte, error) {
	return json.Marshal(encodeState(v))
}

// Append streamed chunks without retaining the encoder's scratch storage.
type snapshotOutput []byte

func (out *snapshotOutput) Write(p []byte) (int, error) {
	*out = append(*out, p...)
	return len(p), nil
}

// For large checkpoints, stream directly into a new buffer sized from the
// previous snapshot. Keep only the byte count across calls. V1 options retain
// the exact workspace v2 encoding, including map order and HTML escaping.
func (v workspaceState) marshalSnapshot(previous int) ([]byte, error) {
	if previous < 64<<10 {
		return v.MarshalJSON()
	}
	// Leave room for small changes, such as adding a visit to a long trail.
	out := make(snapshotOutput, 0, min(previous+previous/16, sessionstate.MaxBytes))
	if err := jsonv2.MarshalWrite(&out, encodeStateWithSessions(v, encodeCheckpointSession), json.DefaultOptionsV1()); err != nil {
		return nil, err
	}
	return out, nil
}

// The streaming encoder consumes these values synchronously. A visit
// is frozen, so its long tip lists can be borrowed until MarshalWrite
// returns. Only the serialized byte buffer can reach the save queue.
// Ordinary encodeState callers still get independent, writable copies.
func encodeCheckpointSession(v savedSession) workspacesnapshot.AppSavedSession {
	visits := v.Trail.Visits
	v.Trail.Visits = nil
	wire := encodeAppSavedSession(v)
	wire.Trail.Visits = snapshotSlice(visits, encodeCheckpointVisit)
	return wire
}

func encodeCheckpointVisit(p savedPage) workspacesnapshot.AppSavedPage {
	if len(p.Query.Tips) < largeVisitTips {
		return encodeAppSavedPage(p)
	}
	ids := p.Query.Tips
	p.Query.Tips = nil
	var requested []string
	if p.RequestedQuery != nil {
		request := *p.RequestedQuery
		requested = request.Query.Tips
		request.Query.Tips = nil
		p.RequestedQuery = &request
	}
	wire := encodeAppSavedPage(p)
	wire.Query.Tips = ids
	if wire.RequestedQuery != nil {
		wire.RequestedQuery.Query.Tips = requested
	}
	return wire
}

// Call directly for complete checkpoints. The wire decoder already checks
// the entire input, including trailing data, before installing the result.
// An outer json.Unmarshal on the runtime type would parse it a second time.
func (v *workspaceState) UnmarshalJSON(data []byte) error {
	var wire workspacesnapshot.State
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	*v = decodeState(wire)
	return nil
}

func snapshotPointer[A, B any](v *A, convert func(A) B) *B {
	if v == nil {
		return nil
	}
	out := convert(*v)
	return &out
}

func snapshotSlice[A, B any](v []A, convert func(A) B) []B {
	if v == nil {
		return nil
	}
	out := make([]B, len(v))
	for i := range v {
		out[i] = convert(v[i])
	}
	return out
}

// renameKeys also converts the keys between a named and a plain string.
func renameKeys[Q, K ~string, A, B any](v map[K]A, convert func(A) B) map[Q]B {
	if v == nil {
		return nil
	}
	out := make(map[Q]B, len(v))
	for key, value := range v {
		out[Q(key)] = convert(value)
	}
	return out
}

func snapshotMap[K comparable, A, B any](v map[K]A, convert func(A) B) map[K]B {
	if v == nil {
		return nil
	}
	out := make(map[K]B, len(v))
	for key, value := range v {
		out[key] = convert(value)
	}
	return out
}
