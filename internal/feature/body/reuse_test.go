package body

import (
	"testing"

	"xggit/internal/filebodyview"
	"xggit/internal/filecontent"
	"xggit/internal/filereading"
	"xggit/internal/gitread"

	"github.com/egoist/mygo/ui/editor"
)

func TestSameDocumentRequiresMatchingKindAndBytes(t *testing.T) {
	source, err := filereading.New(filebodyview.NewDocument(filebodyview.DocumentValues{Source: "text", SourcePath: "a.txt"}, editor.FilePatch{}, nil), true)
	if err != nil {
		t.Fatal(err)
	}
	patch := editor.FilePatch{Hunks: []editor.PatchHunk{{OldStart: 1, NewStart: 1, OldLines: 1, NewLines: 1, Lines: []string{"-x", "+y"}}}}
	diff, err := filereading.New(filebodyview.NewDocument(filebodyview.DocumentValues{HasPatch: true}, patch, nil), false)
	if err != nil {
		t.Fatal(err)
	}
	v := &filecontent.Content{Model: source, Raw: []byte("abc")}
	s := New().WithContent(v, 0)
	if !s.SameDocument(v, false) || New().WithRaw(v.Raw).SameDocument(v, false) || s.WithNotice(nil, true, 0, 0).SameDocument(v, false) {
		t.Fatal("source")
	}
	v.Raw[0] = '!'
	if s.SameDocument(v, false) {
		t.Error("changed content")
	}
	v.Raw[0] = 'a'
	v.Model = diff
	p := s.WithModel(diff)
	if s.SameDocument(v, true) || !p.SameDocument(v, true) || p.SameDocument(v, false) {
		t.Fatal("diff")
	}
	if !s.CanPreview("file.MD", true) || s.CanPreview("file.md", false) || s.CanPreview("file.txt", true) || p.CanPreview("file.md", true) || !New().WithContent(&filecontent.Content{ImageData: "png"}, 0).CanPreview("", false) {
		t.Error("preview")
	}
	if !s.HasContent() || !p.HasContent() || New().HasContent() || !New().WithRaw([]byte{}).HasContent() || !New().WithModel(diff).HasContent() || !New().WithModel(source).HasContent() || !New().WithNotice(nil, true, 0, 0).HasContent() || !New().WithNotice(&gitread.SubmoduleInfo{}, false, 0, 0).HasContent() || !New().WithContent(&filecontent.Content{ImageData: "png"}, 0).HasContent() {
		t.Error("content")
	}
	v.Mode = 1
	if p.SameDocument(v, true) || !s.SameDocument(v, false) {
		t.Fatal("forced source")
	}
}

func TestPlacementClassifiesMissingAndInvalidPositions(t *testing.T) {
	pose, opts := filebodyview.Reading{}, filereading.DiffOptions{}
	s := New()
	if v := s.Placement("source", 1, pose, opts); v.Missing != "当前正文没有该行" || v.Failure != nil {
		t.Fatal(v)
	}
	s = s.WithModel(textModel(t))
	if v := s.Placement("source", 1, pose, opts); v.Missing != "" || v.Failure != nil || !v.Position.Reveal {
		t.Fatal(v)
	}
	if v := s.Placement("source", -1, pose, opts); v.Missing != "" || v.Failure == nil {
		t.Fatal(v)
	}
}
