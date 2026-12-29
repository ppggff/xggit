package body

import (
	"testing"

	"xggit/internal/feature"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
)

func TestBodyAdmissionAndNativeSizeAreIndependent(t *testing.T) {
	if (Availability{Offline: true}).Reason() != "目标仓库或页面已关闭，请重新选择" || (Availability{Present: true, Offline: true}).Reason() != "仓库暂不可用，请重试" {
		t.Fatal("offline and closed admission")
	}
	s := New().WithZoom(3, true)
	p := s.Describe(PageInput{Key: DocumentKey{Run: "run", Path: "a", Revision: "version"}, FileBusy: true, PrimaryBusy: true, Hidden: true, FileGeneration: 3})
	if p.Path != "a" || p.Revision != "version" || !p.Busy || !p.PrimaryBusy || !p.Hidden || p.DiffID == "" {
		t.Fatal(p)
	}
	v := Availability{Present: true, Window: true}
	if got := p.AtWindow(v, func() (float32, bool) { return 42, false }); got.FittedZoom != 0 || got.Unavailable != "" || !got.Window {
		t.Fatal(got)
	}
	if p.AtWindow(v, func() (float32, bool) { return 2, true }).FittedZoom != 2 || p.FittedZoom != 0 {
		t.Fatal("captured position changed the input page")
	}
	if (Page{}).AtWindow(v, nil).FittedZoom != 0 {
		t.Fatal("non-fitted page")
	}
	x, y := Presentations(feature.PresentationSummary{Target: 1}, feature.PresentationSummary{Target: 2})
	if feature.PresentationFact.In(x).Target != 1 || feature.PresentationFact.In(y).Target != 2 {
		t.Fatal("before and after")
	}
}

func TestBodyDeliveryOrdersReplacementRevealAndExpansion(t *testing.T) {
	prior := Viewport{12, filebodyview.Delivery{Kind: "expand", Version: 12, Region: 1}}
	if v := (Update{}).Delivery(prior); v != prior {
		t.Fatal("dropped existing request")
	}
	u := Update{Show: true, Preview: 1, Reveal: true}
	if !u.ChangesPreview(2) || u.ChangesPreview(1) {
		t.Fatal("preview transition")
	}
	if v := u.Delivery(prior); v.Version() != 13 || v.Delivery() != (filebodyview.Delivery{Kind: "reveal", Version: 13}) {
		t.Fatal(v)
	}
	u.Configure = true
	if v := u.Delivery(prior); v.Version() != 14 || v.Delivery() != (filebodyview.Delivery{}) {
		t.Fatal(v)
	}
	u.Edge, u.Direction, u.Region = "after", "next", 4
	if v := u.Delivery(prior); v.Version() != 14 || v.Delivery() != (filebodyview.Delivery{Kind: "expand", FromVersion: 13, Version: 14, Edge: "after", Region: 4, Direction: "next"}) {
		t.Fatal(v)
	}
	if v, move := (Viewport{version: 8}).ReadingDelivery(filereading.Position{Reveal: true}); move || v.Version() != 8 {
		t.Fatal("ignored request changed the reading")
	}
	if v, move := (Viewport{version: 8}).ReadingDelivery(filereading.Position{Reposition: true}); !move || v.Version() != 9 || v.Delivery().Kind != "" {
		t.Fatal("implicit reveal")
	}
	if v, move := (Viewport{version: 8}).ReadingDelivery(filereading.Position{Reposition: true, Reveal: true}); !move || v.Version() != 9 || v.Delivery().Kind != "reveal" || v.Delivery().Version != 9 {
		t.Fatal("missing reveal")
	}
}
