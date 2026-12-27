package filereading

import (
	"fmt"
	"slices"

	"xggit/internal/filebodyview"
	"xggit/internal/readingcontrol"
)

// Position is a proposed change. The caller activates a tab and installs
// this reading together, only after checking the destination.
type Position struct {
	Reading            filebodyview.Reading
	Reposition, Reveal bool
	Missing            bool // requested file line does not exist in the displayed document
}

// PlanPosition keeps both cursors if only the active side changes. A line in
// a compact diff is a file coordinate, not its position in the patch buffer.
func (m *Model) PlanPosition(side string, line int, pose filebodyview.Reading, opts DiffOptions) (Position, error) {
	if line == 0 {
		if (side == "old" || side == "new") && m.HasPatch() && pose.Diff.OldActive != (side == "old") {
			pose.Diff.OldActive = side == "old"
			return Position{Reading: copyReading(pose), Reposition: true}, nil
		}
		return Position{}, nil
	}
	if m == nil {
		return Position{Missing: true}, nil
	}
	row := line
	if side != "source" {
		row = DiffRow(m.Document(), side, line)
	}
	if row == 0 {
		return Position{Missing: true}, nil
	}
	position, err := m.PlanReader(side, readingcontrol.Request{Mode: "goto.apply", Line: fmt.Sprint(row), HasLine: true}, pose, opts)
	if err != nil {
		return Position{}, err
	}
	return Position{Reading: position, Reposition: true, Reveal: true}, nil
}

// DiffRow returns zero for a line outside the displayed hunks.
func DiffRow(doc filebodyview.Document, side string, line int) int {
	return slices.Index(filebodyview.CommentLines(doc, side == "old"), line) + 1
}
