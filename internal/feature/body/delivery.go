package body

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
	"xggit/internal/preferences"
)

// PageInput contains the independent facts supplied at admission. Native
// mounts and the execution that caused a load stay in the application.
type PageInput struct {
	Key                                          DocumentKey
	ID                                           string
	Preview                                      int
	Restoring, FileBusy, DetailBusy, PrimaryBusy bool
	FileGeneration, DetailGeneration             uint64
	Markdown, Focused, Hidden                    bool
	ViewBlocked, DefaultContext                  string
	Options                                      filereading.DiffOptions
}

func (s State) Describe(in PageInput) Page {
	return Page{State: s, Path: in.Key.Path, Revision: in.Key.Revision, Preview: in.Preview,
		Restoring: in.Restoring, Busy: in.FileBusy || in.DetailBusy, PrimaryBusy: in.PrimaryBusy,
		Markdown: in.Markdown, Focused: in.Focused, Hidden: in.Hidden, ViewBlocked: in.ViewBlocked,
		DiffID:         in.Key.Diff(in.ID, s.model, in.FileGeneration, in.DetailGeneration),
		DefaultContext: preferences.DiffContext(in.DefaultContext), Options: in.Options}
}

type Availability struct{ Present, Offline, Window bool }

func (v Availability) Reason() string {
	if !v.Present {
		return "目标仓库或页面已关闭，请重新选择"
	}
	if v.Offline {
		return "仓库暂不可用，请重试"
	}
	return ""
}

func (p Page) AtWindow(v Availability, fitted func() (float32, bool)) Page {
	p.Window, p.Unavailable = v.Window, v.Reason()
	if p.State.Fit() {
		if zoom, ok := fitted(); ok {
			p.FittedZoom = zoom
		}
	}
	return p
}

// Presentations describe the actual before and after values, not the
// command request or the most recent native scroll.
func Presentations(before, after feature.PresentationSummary) (cmdkernel.Target, cmdkernel.Target) {
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&before)}},
		cmdkernel.Target{Facts: cmdkernel.Facts{feature.PresentationFact.Of(&after)}}
}

func (u Update) ChangesPreview(current int) bool { return u.Show && u.Preview != current }

// Viewport is the native half of one document's placement. Every replacement
// invalidates reports from the preceding reading. Only an outstanding reveal
// may cross a checkpoint, never a frame version, focus or expansion gesture.
type Viewport struct {
	version  uint64
	delivery filebodyview.Delivery
}

func (v Viewport) Version() uint64                 { return v.version }
func (v Viewport) Delivery() filebodyview.Delivery { return v.delivery }

func (v Viewport) Detached() Viewport {
	return Viewport{version: v.version}
}

// Place supersedes the previous placement, even if both select the same caret.
func (v Viewport) Place(reveal bool) Viewport {
	next := Viewport{version: v.version + 1}
	if reveal {
		next.delivery = filebodyview.Delivery{Kind: "reveal", Version: next.version}
	}
	return next
}

// Acknowledge consumes the placement only for the frame that displayed it.
// An action within that frame may already have installed a newer request.
func (v Viewport) Acknowledge(sent uint64, feedback Feedback) Viewport {
	if feedback.Acknowledges(sent, v.delivery.Version) {
		return v.Detached()
	}
	return v
}

func (u Update) Delivery(v Viewport) Viewport {
	if u.Reveal {
		v = v.Place(true)
	}
	if u.Configure {
		from := v.version
		v = v.Place(false)
		if u.Edge != "" {
			v.delivery = filebodyview.Delivery{Kind: "expand", FromVersion: from, Version: v.version, Region: u.Region, Direction: u.Direction, Edge: u.Edge}
		}
	}
	return v
}

// Opening the same reader without a line does not replace its position.
func (v Viewport) ReadingDelivery(pos filereading.Position) (Viewport, bool) {
	if !pos.Reposition {
		return v, false
	}
	return v.Place(pos.Reveal), true
}
