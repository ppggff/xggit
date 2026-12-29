package app

// Cross-feature coordination. Bind comparison history controls to the shared history command
// path.

import (
	"xggit/internal/feature/compare"
	"xggit/internal/historyview"
)

func comparisonHistoryControls(f *historyFrame, v *historyview.Values, rows historyListProjection) {
	controls, p := f.controls(), f.page
	p.comparison().Controls(v, compare.HistoryControls{
		Mode: rows.Mode, Fixed: rows.Fixed, Count: rows.Layout.Len(), FindReveal: p.historyFindReveal, RevealSerial: p.historyRevealSerial, Text: f.tr,
		Control: func(label, icon, id string, args compare.HistoryInput, disabled, selected bool) historyview.Control {
			return controls.Control(label, icon, id, historyMenuInput{Panel: args.Panel, Visible: args.Visible}, disabled, selected)
		},
	})
}
