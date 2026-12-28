package app

// Cross-feature coordination. Encode one whole workspace at the storage boundary.

import (
	"xggit/internal/feature/workspace"
)

// workspaceRecord carries the encoder's borrowing mode for the duration
// of one synchronous conversion. The mode is never part of the saved value.
type workspaceRecord struct {
	*workspaceState
	streaming bool
}

// workspaceState is an installation/capture model. Only the explicit wire DTO
// is encoded, so adding a runtime or SDK field cannot change workspace v2.
func (v workspaceState) MarshalJSON() ([]byte, error) { return v.marshalSnapshot(0) }

func (v workspaceState) marshalSnapshot(previous int) ([]byte, error) {
	size := workspace.SnapshotSize(previous)
	return size.Marshal(checkpoints.root.Encoded(workspaceRecord{workspaceState: &v, streaming: size.Streaming()}))
}

// Call directly for complete checkpoints. The wire decoder already checks
// the entire input, including trailing data, before installing the result.
// An outer json.Unmarshal on the runtime type would parse it a second time.
func (v *workspaceState) UnmarshalJSON(data []byte) error {
	wire, err := workspace.ReadSnapshot(data)
	if err != nil {
		return err
	}
	var out workspaceState
	checkpoints.root.Decode(&wire, &workspaceRecord{workspaceState: &out})
	*v = out
	return nil
}
