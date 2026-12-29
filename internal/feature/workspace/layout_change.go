package workspace

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
)

// ResetLayout describes the actual shared layout, including table columns.
// An already empty layout has no value to clear.
func ResetLayout(kind pagekind.Kind, layout TabLayout) (before, after feature.PresentationSummary, err error) {
	if !SupportsLayout(kind) {
		err = fmt.Errorf("当前页面没有可恢复的标签布局")
		return
	}
	before = feature.PresentationSummary{Kind: "tab-layout", Field: string(kind)}
	if !layout.Empty() {
		before.Value = cmdkernel.Key(layout)
	}
	after = feature.PresentationSummary{Kind: "tab-layout", Field: string(kind)}
	return
}
