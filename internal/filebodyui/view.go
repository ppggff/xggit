package filebodyui

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/filebodyview"
	"xggit/internal/stdwidgets"
)

// RenderText owns the source and Diff editors within the complete file surface.
func (r *Runtime) RenderText(c *ui.Context, frame filebodyview.Snapshot) Report {
	n := r.mountedReader(frame)
	if failure := n.mount(frame); failure != "" {
		return n.failureReport(frame, failure)
	}
	values := n.frame.Values()
	n.commentInput.Clear()
	c = c.Key(values.Scene)
	// A changed reading must first be laid out with its published revealed
	// ranges. On the next frame only native viewport geometry is consumed.
	if n.motionPending && n.motionReady && n.viewport.Bounds(c).H > 0 {
		if n.kind == "diff" {
			n.revealDiff(c)
		} else if n.kind == "source" {
			n.motionPending = false

		}
	}
	switch values.Kind {
	case "source":
		if n.code == nil {
			return n.failureReport(frame, "文件正文缺少源码文档合同")
		}
		n.focusWithin = n.codeView(c, values).FocusWithin()
	case "diff":
		if n.diff == nil {
			return n.failureReport(frame, "文件正文缺少 Git patch 文档合同")
		}
		n.focusWithin = n.diffView(c, values).FocusWithin()
	default:
		return n.failureReport(frame, "未知文本正文类型")
	}
	if n.motionPending || values.Delivery.Version != 0 && n.deliveryConsumed != values.Delivery.Version {
		n.motionReady = true
		c.Invalidate()
	}
	report, _ := r.Reading(values.Scene)
	if values.Kind == "diff" && !values.Disabled && n.diff.Layout == editor.DiffSplit && !stdwidgets.PointerHeld(c) {
		if percent := n.diff.SplitWidthPercent(); percent != frame.Options().DiffSplitPercent {
			report.DiffSplitPercent = percent
		}
	}
	report.Comments = n.commentActions
	n.commentActions = nil
	report.Actions = n.actions
	report.Inputs, report.Overlays = n.inputs, n.overlays
	report.ReaderFocusConsumed = n.readerFocusConsumed
	if frame.Surface().Loading {
		report.Comments, report.Actions, report.Inputs, report.Overlays = nil, nil, nil, nil
	}
	n.inputs, n.overlays = nil, nil
	n.readerFocusConsumed = 0
	n.actions = nil
	if values.ReaderFocusKind == "body" && values.ReaderFocusSerial != 0 && r.Focus(values.Scene) {
		report.ReaderFocusConsumed = values.ReaderFocusSerial
	}
	return report
}
