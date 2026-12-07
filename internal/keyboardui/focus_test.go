package keyboardui

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"xggit/internal/filebodyui"
	"xggit/internal/keyboardview"
)

func TestNativeFocusMissingTargetFailsWithoutBusinessCallbacks(t *testing.T) {
	r := New()
	request := keyboardview.Request{Key: "disabled", Identity: "same-mounted-control", Serial: 7}
	var report FocusReport
	tt := ui.NewTester(func(c *ui.Context) {
		r.Begin()
		ui.Text(c, "no mounted reader")
		r.Components(Components{FileBody: filebodyui.New()})
		r.Register(keyboardview.Binding{Key: request.Key, Identity: request.Identity, Kind: "filebody", Scene: "not-mounted", Document: "original"})
		report = r.FinishFocus(c, request, "")
	}, 200, 100)
	for range 4 {
		tt.Frame()
	}
	if !report.Failed || report.Consumed != request.Serial || report.Current != "" {
		t.Fatal("missing native target retried or claimed focus", report)
	}
	request = keyboardview.Request{}
	tt.Frame()
	if report.Consumed != 0 || report.Failed {
		t.Fatal("consumed request replayed", report)
	}
}
