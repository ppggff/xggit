package history

import (
	"testing"
	"xggit/internal/gitread"
)

func TestSamePageQueryPreservesIntentButIgnoresPaging(t *testing.T) {
	a := gitread.Query{Skip: 10, Limit: 20, Tips: []string{"one", "two"}}
	b := gitread.Query{Tips: []string{"one", "two"}}
	if !SamePageQuery(a, b) {
		t.Fatal("window is not part of query intent")
	}
	b.Tips[0] = "other"
	if SamePageQuery(a, b) || SamePageQuery(gitread.Query{}, gitread.Query{Tips: []string{}}) {
		t.Fatal("tips changed")
	}
	b = a
	b.Path = "different"
	if SamePageQuery(a, b) {
		t.Fatal("path changed")
	}
}
