package detail

import (
	"strings"
	"xggit/internal/pagekind"

	"xggit/internal/gitread"
)

// ParentID extends an abbreviated hash until it identifies just this parent.
func ParentID(id string, parents []string, length int) string {
	n := min(len(id), length)
	for _, other := range parents {
		if other == id {
			continue
		}
		for n < len(id) && strings.HasPrefix(other, id[:n]) {
			n++
		}
	}
	return id[:n]
}

// ComparisonLabel shows a pair for an explicit comparison or a choice
// among parents. The ordinary first-parent case needs only the current ID.

func comparisonLabel(pair gitread.Comparison, id string, parents, parent int, explicit bool, short func(string) string) string {
	if pair.Old == "" {
		return short(pair.New)
	}
	if explicit || pair.New != id || parent > 0 || parents > 1 {
		return short(pair.Old) + " → " + short(pair.New)
	}
	return short(id)
}

// PageLabel applies the comparison policy to the selected page. Count
// and ID are enough to label a commit without copying its parent list.
type PageLabel struct {
	Kind                      pagekind.Kind
	Selected, Parent, Parents int
	Visiting                  bool
	CommitID                  string
}

func (v PageLabel) Text(pair gitread.Comparison, short func(string) string) string {
	explicit := v.Selected == 2 || v.Kind.Traits().Comparison && !v.Visiting || v.Kind == pagekind.Stash
	return comparisonLabel(pair, v.CommitID, v.Parents, v.Parent, explicit, short)
}
