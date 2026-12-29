package discussion

import (
	"fmt"
	"sort"
	"strings"

	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
	"xggit/internal/filebodyview"
	"xggit/internal/workingcommentread"
)

// LineReviews relates the stored anchor to a displayed line. In
// particular, a working-tree relocation never changes the draft key.
type LineReviews struct {
	Space, Path, Editing string
	Working              WorkingRows
	Displayed            func(collaboration.Anchor, workingcommentread.Location) (workingcommentread.Location, bool)
	Fresh                func(string, int, int) (collaboration.Anchor, error)
	Retain               func(collaboration.Anchor) bool
}

type ReviewLine struct {
	Key         string
	Anchor      collaboration.Anchor
	first, last int
}

func (published Published) ReviewLines(in LineReviews) []ReviewLine {
	anchors := map[string]collaboration.Anchor{}
	locations := map[string]workingcommentread.Location{}
	for id, anchor := range published.LineAnchors(in.Space) {
		if row, ok := in.Displayed(anchor, in.Working.byID[id]); ok {
			key := collaboration.AnchorEditor(anchor)
			anchors[key], locations[key] = anchor, row
			continue
		}
		if anchor.Path != in.Path {
			continue
		}
		fresh, err := in.Fresh(anchor.Side, anchor.Line, anchor.EndLine)
		if err == nil && SameAnchor(anchor, fresh) {
			anchors[collaboration.AnchorEditor(fresh)] = fresh
		}
	}
	if strings.HasPrefix(in.Editing, "anchor:") {
		anchor, err := ParseAnchor(in.Editing)
		if err == nil && anchor.Kind == "line" && anchor.Path == in.Path {
			fresh, err := in.Fresh(anchor.Side, anchor.Line, anchor.EndLine)
			if err == nil && SameAnchor(anchor, fresh) || in.Retain(anchor) {
				anchors[collaboration.AnchorEditor(anchor)] = anchor
			}
		}
	}

	keys := make([]string, 0, len(anchors))
	for key := range anchors {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]ReviewLine, 0, len(keys))
	for _, key := range keys {
		a := anchors[key]
		v := ReviewLine{Key: key, Anchor: a, first: a.Line, last: a.EndLine}
		if row, ok := locations[key]; ok {
			v.first, v.last = row.Line, row.End
		}
		out = append(out, v)
	}
	return out
}

func (r ReviewLine) View(model collaborationview.Model, text func(string) string) filebodyview.Review {
	label := text("新")
	if r.Anchor.Side == "old" {
		label = text("旧")
	}
	model.Label = fmt.Sprintf("%s L%d", label, r.first)
	if r.last > r.first {
		model.Label += fmt.Sprintf("–L%d", r.last)
	}
	return filebodyview.Review{Key: r.Key, Side: r.Anchor.Side, Line: r.last, Model: model}
}
