package app

import (
	"encoding/json"
	"xggit/internal/workspacesnapshot"
)

// workspaceState is an installation/capture model. Only the explicit wire DTO
// is encoded, so adding a runtime or SDK field cannot change workspace v2.
func (v workspaceState) MarshalJSON() ([]byte, error) {
	return json.Marshal(encodeState(v))
}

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
