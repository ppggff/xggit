package cli

import (
	"strings"
	"xggit/internal/automation"
	"xggit/internal/filebodyview"

	"github.com/egoist/mygo/ui/editor"
)

// ViewportRows consumes only the fresh row slice returned by the native
// mount. Diff rows use source coordinates, including gaps between hunks.
func ViewportRows(doc filebodyview.Document, side string, rows []int) []int {
	var coords []int
	if side != "source" {
		coords = filebodyview.CommentLines(doc, side == "old")
	}
	return viewportNumbers(side, rows, coords)
}

func viewportNumbers(side string, rows, coords []int) []int {
	numbers := rows[:0]
	for _, row := range rows {
		n := row + 1
		if side != "source" {
			if row < 0 || row >= len(coords) {
				continue
			}
			n = coords[row]
		}
		if n > 0 {
			numbers = append(numbers, n)
		}
	}
	return numbers
}

func (r Reading) Viewport(out Data, target ViewTarget, requested string, mounted func(side string) []int) automation.Response {
	side := "source"
	if target.Kind == "diff" {
		side = target.Side
	} else if target.Kind != "source" || requested != "" {
		return Error("unsupported_page")
	}
	rows := mounted(side)
	if len(rows) == 0 {
		return Error("viewport_unavailable")
	}
	var coords []int
	if side != "source" && r.Model.HasPatch() {
		coords = filebodyview.CommentLines(r.Model.Document(), side == "old")
	}
	rows = viewportNumbers(side, rows, coords)
	if len(rows) == 0 {
		return Error("viewport_unavailable")
	}
	snapshot, ok := r.Model.TextSnapshot(side)
	if !ok {
		return Error("content_unavailable")
	}
	items := visibleLines(snapshot, side, rows, coords)
	if len(items) == 0 {
		return Error("content_unavailable")
	}
	out["visible"] = Data{"side": side, "lines": items, "truncated": len(items) < len(rows)}
	return ObjectOK(out)
}

// Use the immutable line index to avoid copying or scanning a whole source
// file for a viewport near EOF. For a diff, advance through source coordinates
// in display order, preserving the first matching row after each hit.
func visibleLines(text editor.Snapshot, side string, rows, coords []int) []Data {
	rows = rows[:min(len(rows), automation.CLISourceLines)]
	items := make([]Data, 0, len(rows))
	budget := automation.CLISourceBytes
	offset := 0
	for len(items) < len(rows) && budget > 0 {
		number := rows[len(items)]
		if side == "source" {
			if number <= offset {
				break
			}
			offset = number - 1
		} else {
			for offset < len(coords) && coords[offset] != number {
				offset++
			}
			if offset >= len(coords) {
				break
			}
		}
		if offset >= text.LineCount() {
			break
		}
		// A fold can skip rows. Read each contiguous visible run once, and
		// never include the bytes of a folded gap in the temporary string.
		run := 1
		for len(items)+run < len(rows) && offset+run < text.LineCount() {
			next := rows[len(items)+run]
			if side == "source" {
				if next != number+run {
					break
				}
			} else if offset+run >= len(coords) || coords[offset+run] != next {
				break
			}
			run++
		}
		start := text.LineStart(offset)
		block := text.Slice(start, min(text.LineEnd(offset+run-1), start+budget))
		for range run {
			line, rest, _ := strings.Cut(block, "\n")
			budget -= len(line) + 1
			if budget < 0 {
				return items
			}
			items = append(items, Data{"number": rows[len(items)], "text": line})
			block = rest
		}
		offset += run
	}
	return items
}
