package history

import (
	"testing"
	"xggit/internal/gitread"
)

func TestReusableFileHistoryRequiresABareSingleTip(t *testing.T) {
	q := gitread.Query{Tips: []string{"one"}}
	if !(State{}).WithQuery(q).ReusableFile() {
		t.Fatal(q)
	}
	for _, change := range []func(*gitread.Query){
		func(v *gitread.Query) { v.Tips = nil }, func(v *gitread.Query) { v.Tips = []string{"a", "b"} }, func(v *gitread.Query) { v.Since = "a" }, func(v *gitread.Query) { v.Until = "b" },
		func(v *gitread.Query) { v.Exact = []string{"a"} }, func(v *gitread.Query) { v.Filters = []gitread.HistoryFilter{{Path: "a"}} }, func(v *gitread.Query) { v.Text = "b" },
	} {
		next := q
		change(&next)
		if (State{}).WithQuery(next).ReusableFile() {
			t.Error(next)
		}
	}
}
