package files

import (
	"testing"
	"xggit/internal/stdwidgets"
)

func TestUnpublishedFileDropsListAndAnchor(t *testing.T) {
	pos := TreePosition{Files: stdwidgets.ListPosition{Row: 11}, FilesAnchor: "old"}
	if got := pos.WithoutFile(); got != (TreePosition{}) || pos.Files.Row != 11 {
		t.Fatal(got)
	}
}
