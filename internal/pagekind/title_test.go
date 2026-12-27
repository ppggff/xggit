package pagekind

import "testing"

func TestHeadingTranslatesOnlyGeneratedText(t *testing.T) {
	text := func(key string) string { return "[" + key + "]" }
	for _, tc := range []struct {
		kind Kind
		in   Heading
		want string
	}{
		{History, Heading{Title: "my history"}, "my history"},
		{Tag, Heading{RawTag: true, TagLabel: "标签", TagID: "a"}, "[标签] · a"},
		{Tag, Heading{Title: "Tag · saved"}, "[标签] · saved"},
		{History, Heading{Title: "history"}, "[历史]"}, {History, Heading{Title: "History"}, "[历史]"}, {History, Heading{Title: "历史"}, "[历史]"},
		{Compare, Heading{Title: "比较 · orig", Pair: true, Old: "a", New: "b"}, "[比较] · a → b"},
		{Compare, Heading{Title: "比较", Pair: true, Old: "1", New: "2"}, "[比较] · 1 → 2"},
		{Compare, Heading{Title: "比较"}, "[比较]"},
		{Compare, Heading{Title: "raw", Path: "a/raw"}, "[文件] · raw"},
		{Compare, Heading{Title: "不翻译", Path: "a/raw", Pair: true}, "不翻译"},
		{Compare, Heading{Title: "."}, "."},
		{Search, Heading{Title: "搜索"}, "[代码搜索]"},
		{Search, Heading{Title: "Search"}, "Search"},
		{Kind("future"), Heading{Title: "历史", RawTag: true, Pair: true, Path: "历史"}, "历史"},
	} {
		if got := tc.kind.Heading(tc.in, text); got != tc.want {
			t.Error(tc, got)
		}
	}
}
