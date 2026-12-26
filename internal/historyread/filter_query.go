package historyread

import (
	"slices"
	"xggit/internal/gitread"
)

// FilterQuery captures filter intent independently of the loaded window
// and the tips at which the query happened to start.
func FilterQuery(q gitread.Query) gitread.Query {
	q.Skip = 0
	q.Limit = 0
	q.Tips = nil
	q.Filters = slices.Clone(q.Filters)
	q.Exact = slices.Clone(q.Exact)
	if len(q.Filters) == 0 {
		q.Filters = nil
	}
	if len(q.Exact) == 0 {
		q.Exact = nil
	}
	return q
}
