package workspace

import (
	"xggit/internal/feature"
)

const UndoClosePage feature.Undo = "close-page"

type Host interface{ feature.Host }

func Feature() feature.Feature[Host] {
	return feature.Feature[Host]{Name: "workspace", Inverses: []feature.Inverse{ClosedPage{}}, Policies: []feature.UndoPolicy{{ID: UndoClosePage, Kinds: []string{"close-page"}, Condition: "可恢复的非主历史页面实际关闭后"}}}
}
