package historyview

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/historyrow"
)

// CommitStyle captures only presentation values used by the virtual table.
type CommitStyle struct {
	Projection, Head string
	Short            int
	Palette          [5]ui.Color
	Text             historyrow.Format
	Now              time.Time
	Shared           map[string]bool
	Sides            []string
}

func (s CommitStyle) Color(key string) ui.Color {
	return s.Palette[historyrow.ColorIndex(key)]
}
func NewCommitRows(doc historyrow.Document, style CommitStyle, badges map[string][]Badge) Snapshot {
	style.Shared = maps.Clone(style.Shared)
	style.Sides = slices.Clone(style.Sides)
	badges = maps.Clone(badges)
	for id, v := range badges {
		badges[id] = cloneRow(Row{Badges: v}).Badges
	}
	return Snapshot{doc: doc, commitStyle: style, badges: badges}
}
func (s Snapshot) commitRow(i int) Row {
	d, style := s.doc, s.commitStyle
	co := d.Commit(i)
	id := co.OID
	_, lane, hidden, boundary, can, folded := d.Lane(i)
	row := Row{
		OID: id, Key: style.Projection + ":" + id, Subject: co.Subject(), MessageTooltip: co.Message,
		Author: co.Author, Committer: co.Identity().Committer, AuthorTooltip: style.Text.Person(co), AuthorEmail: co.Identity().Email,
		Date: time.Unix(co.Time, 0).Format("2006-01-02"), DateTooltip: style.Text.Date(co, style.Now),
		Hash: id[:min(len(id), style.Short)], Lane: lane, Hidden: hidden, Color: style.Palette[d.ColorSlot(i)],
		Boundary: boundary, CanFold: can, Folded: folded, Head: id == style.Head, Badges: slices.Clone(s.badges[id]),
	}
	if co.Time == 0 && co.Author == "" && co.Message == "" {
		row.Date, row.DateTooltip = "", ""
	} else {
		row.CardDate = time.Unix(co.Time, 0).Format("2006-01-02 15:04") + " · " + style.Text.RelativeTime(co.Time, style.Now)
	}
	if i < len(style.Sides) {
		row.ComparisonSide = style.Sides[i]
	}
	if style.Shared[id] {
		row.Dimmed = true
		row.Color.A = 100
	}
	row.GraphTooltip = row.Hash + " · " + row.Subject
	for j := range row.Badges {
		row.Badges[j].Menu = cloneMenu(row.Badges[j].Menu)
		row.GraphTooltip += "\n" + row.Badges[j].Label
	}
	if len(co.Parents) > 0 {
		row.GraphTooltip += "\n" + strings.Join(co.Parents, "\n")
	}
	if edges := d.EdgeCount(i); edges > 0 {
		row.Edges = make([]Edge, edges)
	}
	indexedFocus := s.firstFocusedChild == nil && i < len(s.commitFocus)
	for j := range row.Edges {
		edge, target := d.EdgeWithTarget(i, j)
		row.Edges[j] = Edge{From: edge.From, To: edge.To, Start: edge.Start, End: edge.End, Color: style.Palette[d.ColorSlot(target)], Source: edge.Source, Target: edge.Target}
		if indexedFocus && target < len(s.commitFocus) {
			if edge.Start == 0 {
				start := d.FirstRelatedChild(target, s.commitFocus)
				row.Edges[j].Focused = start != 0 && start <= i
			} else {
				row.Edges[j].Focused = s.commitFocus[i]&s.commitFocus[target]&3 != 0
			}
		}
		if style.Shared[edge.Source] && style.Shared[edge.Target] {
			row.Edges[j].Color.A = 100
		}
	}
	if !d.Highlight(id) {
		return row
	}
	row.SubjectMatches = nonemptyRanges(d.Matches(row.Subject, true))
	row.AuthorMatches = nonemptyRanges(d.Matches(row.Author, false))
	row.HashMatches = nonemptyRanges(d.FieldMatches("hash", row.OID))
	row.DateMatches = nonemptyRanges(d.FieldMatches("date", row.Date))
	row.CommitterMatches = nonemptyRanges(d.FieldMatches("committer", row.Committer))
	if len(row.AuthorMatches) != 0 && row.Author == row.Committer {
		row.CommitterMatches = nil
	}
	if len(row.CommitterMatches) > 0 {
		row.AuthorTooltip += " · " + row.Committer
		row = row.withMatch(row.Committer, row.CommitterMatches[0].Start, row.CommitterMatches[0].End)
	} else if len(row.AuthorMatches) > 0 && s.values.LocateMode {
		row = row.withMatch(row.Author, row.AuthorMatches[0].Start, row.AuthorMatches[0].End)
	}
	refMatch := false
	for i, b := range row.Badges {
		row.Badges[i].Matched = len(d.FieldMatches("ref", b.Label)) > 0
		refMatch = refMatch || row.Badges[i].Matched
	}
	if len(row.SubjectMatches) == 0 && row.MessageTooltip != row.Subject {
		if start, end := d.FirstMessageMatch(row.MessageTooltip); end > start {
			row.BodyMatch = true
			row = row.withMatch(row.MessageTooltip, start, end)
		}
	}
	row.IndirectMatch = s.values.LocateHint != "" && !row.BodyMatch && !refMatch &&
		len(row.SubjectMatches)+len(row.AuthorMatches)+len(row.CommitterMatches)+len(row.HashMatches)+len(row.DateMatches) == 0
	return row.revealHash()
}
func nonemptyRanges(pairs [][]int) []TextRange {
	var result []TextRange
	for _, p := range pairs {
		if p[1] > p[0] {
			result = append(result, TextRange{Start: p[0], End: p[1]})
		}
	}
	return result
}
