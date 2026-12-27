package pagekind

import (
	"path"
	"strings"
)

// Heading describes the parts that can change with the current hash length
// and locale. The original title stays in the saved workspace.
type Heading struct {
	Title, Path     string
	RawTag          bool
	TagLabel, TagID string
	Pair            bool
	Old, New        string
}

func (k Kind) Heading(h Heading, text func(string) string) string {
	switch k {
	case Tag:
		if h.RawTag {
			return text(h.TagLabel) + " · " + h.TagID
		}
	case History:
		if h.Title == "history" || h.Title == "History" || h.Title == "历史" {
			return text("历史")
		}
	case Compare:
		if h.Pair && (h.Title == "比较" || strings.HasPrefix(h.Title, "比较 · ")) {
			return text("比较") + " · " + h.Old + " → " + h.New
		}
		if h.Title == "比较" {
			return text("比较")
		}
		if h.Path != "" && h.Title == path.Base(h.Path) {
			return text("文件") + " · " + h.Title
		}
	case Search:
		if h.Title == "搜索" {
			return text("代码搜索")
		}
	}
	return k.Title(h.Title, text)
}
