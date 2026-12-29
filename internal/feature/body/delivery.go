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

// Delivery follows the original order. The host has already archived and
// invalidated the old placement when the preview changes.
func (u Update) Delivery(version uint64, pending filebodyview.Delivery) (uint64, filebodyview.Delivery) {
	if u.Reveal {
		version++
		pending = filebodyview.Delivery{Kind: "reveal", Version: version}
	}
	if u.Configure {
		from := version
		version++
		pending = filebodyview.Delivery{}
		if u.Edge != "" {
			pending = filebodyview.Delivery{Kind: "expand", FromVersion: from, Version: version, Region: u.Region, Direction: u.Direction, Edge: u.Edge}
		}
	}
	return version, pending
}

// Placement is consumed only when a file target requests a new position.
// Repositioning without a reveal invalidates any older queued expansion.
func ReadingDelivery(pos filereading.Position, version uint64) (uint64, filebodyview.Delivery, bool) {
	if !pos.Reposition {
		return version, filebodyview.Delivery{}, false
	}
	version++
	if pos.Reveal {
		return version, filebodyview.Delivery{Kind: "reveal", Version: version}, true
	}
	return version, filebodyview.Delivery{}, true
}
