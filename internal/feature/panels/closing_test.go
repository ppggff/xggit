package panels

import (
	"errors"
	"slices"
	"testing"
	"time"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

func TestClosureValidatesOnlyItsOriginalPanel(t *testing.T) {
	now := time.Unix(70, 0)
	notice := (State{}).WithFeedback(Record{ID: "note", Kind: "copied", At: now}).NoticeSummary(now)
	if !notice.Visible || notice.Key != "note" || notice.Panel != "notification" {
		t.Fatal(notice)
	}
	for _, token := range []string{"", "old"} {
		if _, err := (CloseRequest{Panel: "notification", ProjectionToken: token}).Prepare(notice, CloseContext{}); err == nil {
			t.Fatal("old notice", token)
		}
	}
	plan, err := (CloseRequest{Panel: "notification", ProjectionToken: "note"}).Prepare(notice, CloseContext{})
	if err != nil || !plan.Modified || plan.Next.Visible || plan.Next.Key != "" || *feature.PanelFact.In(plan.Before) != *notice || *feature.PanelFact.In(plan.After) != plan.Next || !notice.Visible {
		t.Fatal(plan, err)
	}
	about := &feature.PanelSummary{Panel: "about", Visible: true, Session: 2}
	if _, err := (CloseRequest{Panel: "about", ProjectionToken: "old"}).Prepare(about, CloseContext{AboutToken: func() string { return "new" }, Text: func(s string) string { return "!" + s }}); err == nil || err.Error() != "!原关于面板已变化" {
		t.Fatal(err)
	}
	plan, err = (CloseRequest{Panel: "about"}).Prepare(about, CloseContext{})
	if err != nil || plan.Next.Session != 3 {
		t.Fatal(plan, err)
	}
	path := "文件"
	export := ExportSummary(path)
	if !export.Visible || export.Bytes != len(path) || export.Key != cmdkernel.Key(path) {
		t.Fatal(export)
	}
	request := CloseRequest{Panel: "export-notice", ProjectionToken: "old"}
	for _, record := range []Record{{Kind: "exported", ID: "new"}, {Kind: "copied", ID: "old"}, {Kind: "exported", ID: "old"}} {
		plan, err = request.Prepare(export, CloseContext{Active: func() Record { return record }})
		if record.Kind == "exported" && record.ID == "old" {
			if err != nil || plan.Next != *ExportSummary("") || plan.ReadNotice != "old" {
				t.Fatal(record, plan, err)
			}
		} else if err == nil {
			t.Fatal(record)
		}
	}
	ssh := &feature.PanelSummary{Panel: "ssh", Visible: true}
	plan, err = (CloseRequest{Panel: "ssh"}).Prepare(ssh, CloseContext{ClosedSSH: func() string { return "closed" }})
	if err != nil || plan.Next.Key != "closed" || plan.Next.Session != 1 {
		t.Fatal(plan, err)
	}
}
func TestCompanionClosureOrderAndFailure(t *testing.T) {
	var closed []string
	if err := CloseAfter(feature.KeepWindows, nil); err != nil {
		t.Fatal(err)
	}
	if err := CloseAfter(feature.DismissCommandPanel, func(name string) error { closed = append(closed, name); return nil }); err != nil || !slices.Equal(closed, []string{"commands"}) {
		t.Fatal(closed, err)
	}
	closed = nil
	err := CloseAfter(feature.ShowNavigator, func(name string) error { closed = append(closed, name); return nil })
	if err != nil || !slices.Equal(closed, []string{"commands", "command-library"}) {
		t.Fatal(closed, err)
	}
	expected := errors.New("failure")
	if err = CloseAfter(feature.ShowNavigator, func(name string) error {
		if name != "commands" {
			t.Fatal(name)
		}
		return expected
	}); err != expected {
		t.Fatal(err)
	}
}
