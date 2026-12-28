package pages

import (
	"strings"
	"testing"
	"xggit/internal/gitread"
)

func TestFileDefaultsUseTheSelectedDeletionForHistory(t *testing.T) {
	v := map[string]string{}
	id := strings.Repeat("e", 40)
	FileDefaults(v, true, FileLocation{File: gitread.File{Status: "D", Path: "before"}, Comparison: gitread.Comparison{New: id}, Source: "HEAD"})
	if v["revision"] != id || v["path"] != "before" || SideDefault("") != "old" || SideDefault("conflicts") != "ours" {
		t.Fatal(v)
	}
}
