package history

import (
	"reflect"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

// The chosen tips belong to the page. The loaded skip/limit window does
// not. Preserve nil versus empty for tips while using the usual filter
// normalization for the rest of the query.
func SamePageQuery(a, b gitread.Query) bool {
	return reflect.DeepEqual(a.Tips, b.Tips) && reflect.DeepEqual(historyread.FilterQuery(a), historyread.FilterQuery(b))
}
