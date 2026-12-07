package filebodyview

import "github.com/egoist/mygo/ui/editor"

const EOFText = `\ No newline at end of file`

type EOFMarker struct {
	Old  bool
	Line int
}

// Markers are display-buffer coordinates of Git's original preceding line.
// They are detached values; no renderer or writable annotation escapes.
func Markers(patch editor.FilePatch) []EOFMarker {
	markers := []EOFMarker{}
	old, next := 0, 0
	for _, h := range patch.Hunks {
		previous := byte(0)
		for _, line := range h.Lines {
			if len(line) == 0 {
				continue
			}
			if line[0] == '\\' {
				if previous == '-' || previous == ' ' {
					markers = append(markers, EOFMarker{Old: true, Line: old - 1})
				}
				if previous == '+' || previous == ' ' {
					markers = append(markers, EOFMarker{Line: next - 1})
				}
				previous = 0
				continue
			}
			previous = line[0]
			if previous != '+' {
				old++
			}
			if previous != '-' {
				next++
			}
		}
	}
	return markers
}
