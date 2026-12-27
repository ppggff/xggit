package app

// Cross-feature coordination. Encode one whole workspace at the storage boundary.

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
	if err := jsonv2.MarshalWrite(&out, v.encoded(true), json.DefaultOptionsV1()); err != nil {
		return nil, err
	}
	return out, nil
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
