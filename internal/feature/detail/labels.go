package detail

import (
	"strings"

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
func ComparisonLabel(pair gitread.Comparison, commit gitread.Commit, parent int, explicit bool, short func(string) string) string {
	if pair.Old == "" {
		return short(pair.New)
	}
	if explicit || pair.New != commit.OID || parent > 0 || len(commit.Parents) > 1 {
		return short(pair.Old) + " → " + short(pair.New)
	}
	return short(commit.OID)
}
