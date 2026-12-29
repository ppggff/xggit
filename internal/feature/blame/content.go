// Package blame shows, on a page of its own, which commit each line of a file
// comes from.
package blame

import (
	"context"
	"slices"
	"strings"

	"xggit/internal/blameview"
	"xggit/internal/gitread"
	"xggit/internal/historyread"

	"github.com/egoist/mygo/ui/editor"
)

// Content is what was read of a file. It never changes. The zero value has no
// lines.
type Content struct {
	lines    []gitread.BlameLine
	document blameview.Document
	// The toolbar needs only the two outer group boundaries. Computing
	// destinations remains the job of GroupRow when the user moves.
	firstGroupEnd, lastGroupStart int
}

// ContentOf prepares the lines for display, which takes long enough to belong to
// the read.
func ContentOf(path string, lines []gitread.BlameLine) Content {
	return ownedContent(path, slices.Clone(lines))
}

// The Git reader hands a newly allocated result to this feature.
func ownedContent(path string, lines []gitread.BlameLine) Content {
	colors := tokens(path, lines)
	rows := make([]blameview.Row, len(lines))
	// Menu identities and commit validity are shared by all rows of one
	// commit. Keep the first occurrence, including for uncommitted lines.
	// Reserve the upper bound so highly fragmented histories do not grow
	// and rehash this temporary index repeatedly during a read.
	first := make(map[string]int, len(lines))
	firstEnd, lastStart := len(lines), 0
	for i, line := range lines {
		if i > 0 && lines[i-1].OID != line.OID {
			firstEnd = min(firstEnd, i)
			lastStart = i
		}
		row := blameview.Row{Line: line.Line, OID: line.OID, Author: line.Author, Email: line.Email, Committer: line.Committer, CommitterEmail: line.CommitterEmail, Text: line.Text}
		if j, ok := first[line.OID]; ok {
			row.PersonRow = j
			row.Navigable = rows[j].Navigable
		} else {
			first[line.OID] = i
			row.PersonRow = i
			row.Navigable = Navigable(line.OID)
			row.NoAuthorSearch = strings.TrimSpace(line.Author) == "" && strings.TrimSpace(line.Email) == ""
			row.NoCommitterSearch = strings.TrimSpace(line.Committer) == "" && strings.TrimSpace(line.CommitterEmail) == ""
		}
		rows[i] = row
		if i < len(colors) {
			rows[i].Tokens = colors[i]
		}
	}
	return Content{
		lines:         lines,
		document:      blameview.NewDocument(blameview.DocumentValues{}, rows),
		firstGroupEnd: firstEnd, lastGroupStart: lastStart,
	}
}

// Read reads the target. A saved one first has to be found again: its location
// must still belong to the repository common, and the answer is what was opened
// there.
func Read(ctx context.Context, repo *gitread.Repo, common string, target Target) (*gitread.Repo, Content, error) {
	var lines []gitread.BlameLine
	var err error
	if target.Unverified {
		var restored historyread.RestoreResult
		restored, err = historyread.Restore(ctx, historyread.RestoreRequest{Location: target.Location, Common: common, Kind: "blame", Revision: target.Revision, Path: target.Path})
		repo, lines = restored.Repo, restored.Blame
	} else {
		lines, err = repo.Blame(ctx, target.Revision, target.Path)
	}
	if err != nil {
		return repo, Content{}, err
	}
	return repo, ownedContent(target.Path, lines), nil
}

func (c Content) Len() int                   { return len(c.lines) }
func (c Content) Lines() []gitread.BlameLine { return slices.Clone(c.lines) }

func (c Content) rowOf(v Target) int {
	if v.Line > 0 {
		for i, line := range c.lines {
			if line.Line == v.Line {
				return i
			}
		}
		return -1
	}
	if v.Row >= 0 && v.Row < len(c.lines) {
		return v.Row
	}
	return -1
}

// tokens colors the lines in the order of the file, because a comment may go on
// over several of them. A large file stays plain.
func tokens(path string, lines []gitread.BlameLine) [][]editor.Token {
	lang := editor.LanguageFor(path)
	if lang == nil || lang.Tokenizer == nil {
		return nil
	}
	total := 0
	for _, line := range lines {
		total += len(line.Text)
		if total > 2<<20 || len(line.Text) > 64<<10 {
			return nil
		}
	}
	out := make([][]editor.Token, len(lines))
	state := uint64(0)
	for i, line := range lines {
		out[i], state = lang.Tokenizer.Tokenize(line.Text, state, nil)
	}
	return out
}

// Navigable reports a commit that can be opened, unlike uncommitted lines.
func Navigable(oid string) bool {
	if len(oid) != 40 && len(oid) != 64 {
		return false
	}
	nonzero := false
	for _, r := range oid {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
		nonzero = nonzero || r != '0'
	}
	return nonzero
}

// TakeFixed transfers a successful fixed-file read into the immutable
// blame document on the worker. The published history result no longer
// holds a second reference to the backing slice.
func TakeFixed(req historyread.FixedFileRequest, result *historyread.FixedFileResult) (Target, Content, bool) {
	if req.Kind != "blame" {
		return Target{}, Content{}, false
	}
	target := Target{Location: result.Repo.Location(), Revision: req.Revision, Path: req.Path, Row: -1}
	lines := result.Lines
	result.Lines = nil
	return target, ownedContent(req.Path, lines), true
}
