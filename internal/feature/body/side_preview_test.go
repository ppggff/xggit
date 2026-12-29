package body

import (
	"testing"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"

	"github.com/egoist/mygo/ui/editor"
)

func TestSidePreviewRestoresOnlySupportedView(t *testing.T) {
	m, err := filereading.New(filebodyview.NewDocument(filebodyview.DocumentValues{SourcePath: "a.md", Source: "body"}, editor.FilePatch{}, nil), true)
	if err != nil {
		t.Fatal(err)
	}
	s := State{}.WithModel(m)
	if !s.SidePreview(1, "a", false) || s.SidePreview(2, "a", true) || !s.SidePreview(2, "a.md", true) || s.SidePreview(2, "a.md", false) || (State{}).SidePreview(1, "a", false) {
		t.Fatal("wrong side preview")
	}
}
