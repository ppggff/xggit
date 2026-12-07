package filebodyui

import (
	"slices"
	"xggit/internal/filebodyview"
)

// A formal effect may carry this one-use native layout hint. It never decides
// business expansion: the after ranges have already been published by Core.
// Restore/new mounts/skipped versions have no old painted geometry to retain.
func (n *native) installExpansionGeometry(frame filebodyview.Snapshot) bool {
	values := frame.Values()
	hint := values.Delivery
	if hint.Kind != "expand" || hint.Version == 0 || hint.Version != values.ReadingVersion || hint.FromVersion != n.readingVersion || n.kind != "diff" || values.Kind != "diff" || n.diff == nil || n.diffPaintedDocument != values.DocumentID || n.diffPaintedVersion != hint.FromVersion || n.diffPaintedOptions != frame.Options() || n.frame.Values().DocumentID != values.DocumentID {
		return true
	}
	if hint.Edge != "above" && hint.Edge != "below" {
		return false
	}
	if !n.diff.ExpandRegionAt(hint.Region, hint.Direction, hint.Edge) {
		return false
	}
	if !slices.Equal(n.diff.SnapshotReading().Revealed, frame.Reading().Diff.Revealed) {
		return false
	}
	n.stagedExpansionVersion = hint.Version
	return true
}
