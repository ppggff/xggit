package discussion

import (
	"fmt"
	"iter"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
	"xggit/internal/pagekind"
	"xggit/internal/sourceread"
)

type PendingLocation struct {
	Kind                    pagekind.Kind
	Commit, Path, SourceRev string
	Selected, Mode, Preview int
	Comparison              gitread.Comparison
}

func (s PendingLocation) Matches(location collaboration.Anchor) bool {
	if location.Worktree != "" {
		return false
	}
	switch location.Kind {
	case "commit":
		return s.Kind.Traits().List == pagekind.Commits && s.Commit == location.OID && s.Selected <= 1
	case "comparison":
		return (s.Kind == pagekind.Compare || s.Selected == 2) && s.Comparison.Old == location.Old && s.Comparison.New == location.New
	case "line":
		if location.Old == location.New {
			return s.Mode == 1 && s.Path == location.Path && s.SourceRev == location.New
		}
		return s.Path == location.Path && s.Comparison.Old == location.Old && s.Comparison.New == location.New && s.Preview == 0
	}
	return false
}

type VisibleLocation struct {
	Preview                int
	HasSource, HasDiff     bool
	Path, Source, Revision string
	Text                   func() string
}

func (v VisibleLocation) Matches(location collaboration.Anchor, content func() Content) bool {
	if location.Kind != "line" {
		return SameAnchor(content().Anchor, location)
	}
	if location.Worktree == "" && location.Old == location.New && historyread.FixedRevision(location.New) {
		return v.Preview == 1 && v.HasSource && v.Revision == location.New && v.Source == location.Path && location.Context != "" &&
			sourceread.LineFingerprint(v.Text(), location.Line, location.EndLine) == location.Context
	}
	if v.Preview != 0 || !v.HasDiff || v.Path != location.Path {
		return false
	}
	fresh, err := content().Line(location.Side, location.Line, location.EndLine)
	if err != nil {
		return false
	}
	if location.Worktree != "" {
		return fresh.Worktree == location.Worktree && fresh.Source == location.Source && fresh.Context == location.Context
	}
	return SameAnchor(fresh, location)
}
func DestinationLine(a collaboration.Anchor) (string, int) {
	if a.Kind != "line" {
		return "", 0
	}
	if a.Old == a.New && a.Worktree == "" {
		return "source", a.Line
	}
	return a.Side, a.Line
}

func LocationPage[P any](anchor collaboration.Anchor, origin P, pages iter.Seq2[int, P], location func(P) string) (P, error) {
	if Working(anchor) && anchor.Worktree != "" && anchor.Worktree != location(origin) {
		for _, candidate := range pages {
			if location(candidate) == anchor.Worktree {
				return candidate, nil
			}
		}
		var empty P
		return empty, fmt.Errorf("请先打开评论所属的工作区")
	}
	return origin, nil
}
