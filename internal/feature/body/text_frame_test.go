package body

import (
	"testing"

	"xggit/internal/filebodyview"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

func TestTextFrameKeepsReaderAndRevealVersionsSeparate(t *testing.T) {
	s := sourceForPlacement(t)
	if _, err := s.InstalledDocument(0); err == nil {
		t.Fatal("unversioned document")
	}
	if d, err := s.InstalledDocument(1); err != nil || d.Values().Source != "text" {
		t.Fatal(d, err)
	}
	if _, err := New().InstalledDocument(0); err != nil {
		t.Fatal(err)
	}
	r := TextInput{Kind: pagekind.Artifact, Version: 9, Delivery: filebodyview.Delivery{Kind: "reveal", Version: 8}}
	f := s.TextFrame(r)
	if f.Values.Delivery.Kind != "" || f.Values.Disabled || f.Targets[0] != "source" {
		t.Fatal(f)
	}
	r.FileBusy = true
	if x := s.TextFrame(r); !x.Values.Disabled || x.Targets[0] != "" {
		t.Fatal("busy artifact reader")
	}
	r.Kind, r.FileBusy, r.Ready, r.Delivery.Version = pagekind.History, false, true, 9
	f = s.TextFrame(r)
	if f.Values.Kind != "diff" || f.Targets != [2]string{"old", "new"} || f.Values.Delivery.Kind != "reveal" {
		t.Fatal(f)
	}
	f.ReaderKeys("source", "s", "x", "doc", "new", "find", 3)
	f.ReaderKeys("old", "o", "y", "old", "new", "find", 3)
	f.ReaderKeys("other", "?", "?", "new", "new", "find", 3)
	if f.Values.ReaderFocusSerial != 0 {
		t.Fatal("unknown or foreign focus")
	}
	f.ReaderKeys("new", "n", "z", "new", "new", "find", 3)
	if f.Values.ReaderFocusTarget != "new" || f.Values.ReaderFocusSerial != 3 || f.Values.SourceFindKey != "s" || f.Values.OldGoToKey != "y" || f.Values.NewGoToKey != "z" {
		t.Fatal(f.Values)
	}
	f.Values.Disabled = true
	if !f.ShowReviews(false, func() bool { return true }) || f.ShowReviews(true, nil) || f.ShowReviews(false, func() bool { return false }) {
		t.Fatal("stale discussion mount")
	}
	r.Preview = 2
	if p := s.TextFrame(r); p.Values.Kind != "preview" || p.Targets[0] != "" {
		t.Fatal(p)
	}
}

func TestTextLabelsUseResolvedSourceAndRevision(t *testing.T) {
	same := func(s string) string { return s }
	var v filebodyview.Options
	SourceLabels(&v, []UIDiffSource{{Revision: "empty"}, {Revision: "rev", Path: "path"}}, [2]gitread.Commit{{}, {Message: "title"}}, "empty", same, same)
	if v.DiffSources[0].Label != "旧侧 空树" || v.DiffSources[0].Tooltip != "empty\n此侧无文件" || v.DiffSources[1].Tooltip != "title\nrev\npath" {
		t.Fatal(v.DiffSources)
	}
	TextLabels(&v, "full", same)
	if v.ContextLines != -1 || v.DiffLabels.CommentSelection == "" || v.ReaderLabels.CloseFind == "" {
		t.Fatal("full context")
	}
	TextLabels(&v, "3", same)
	if v.ContextLines != 3 {
		t.Fatal(v.ContextLines)
	}
}
