package detail

import (
	"xggit/internal/detailui"
	"xggit/internal/detailview"
	"xggit/internal/viewstate"
)

// AcceptInfo checks both the original mount and its current document.
// Avoid computing a document identity until cheaper incarnation checks pass.
func AcceptInfo(pose detailui.Pose, version uint64, scene, document string, current func() string) bool {
	return pose.Ready && pose.Version == version && pose.Scene == scene && pose.DocumentID == document && pose.DocumentID == current() && viewstate.ValidCoordinate(float64(pose.X)) && viewstate.ValidCoordinate(float64(pose.Y))
}
func (s State) InfoReading() detailview.Reading { return detailview.Reading{X: s.x, Y: s.y} }
