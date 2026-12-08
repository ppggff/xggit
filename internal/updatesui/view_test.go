package updatesui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/updatesview"
)

func TestReleaseNotesScrollInsideUpdatePanel(t *testing.T) {
	v := updatesview.Values{
		Scene: "update-panel", Open: true, NotesRevision: 1,
		Notes:   "# First release item\n\n" + strings.Repeat("- A change to show in a long release.\n", 35) + "\nLast release item",
		Primary: updatesview.Button{Key: "install", Kind: updatesview.Install, Label: "Download and install"},
	}
	runtime := New()
	tt := ui.NewTester(func(c *ui.Context) {
		runtime.Render(c, updatesview.New(v, nil, nil))
	}, 800, 540)
	box, ok := tt.Find("更新说明")
	install, canInstall := tt.Find("Download and install")
	if !ok || !canInstall || box.H > 220 || install.Y < box.Y+box.H {
		t.Fatalf("notes or install button outside the expected layout: %v %v %v", box, install, tt.Texts())
	}
	visible := func(label string) bool {
		row, found := tt.Find(label)
		return found && row.W > 0 && row.H > 0 && row.Y+row.H/2 >= box.Y && row.Y+row.H/2 < box.Y+box.H
	}
	if !visible("First release item") || visible("Last release item") {
		t.Fatal("notes did not start at the top")
	}

	tt.Scroll(box.X+box.W/2, box.Y+box.H/2, 0, 3000)
	tt.Frame()
	if !visible("Last release item") || visible("First release item") {
		first, firstFound := tt.Find("First release item")
		last, lastFound := tt.Find("Last release item")
		t.Fatalf("the notes did not scroll to the end: box=%v first=%v/%v last=%v/%v", box, first, firstFound, last, lastFound)
	}
	if after, found := tt.Find("Download and install"); !found || after != install {
		t.Fatalf("scroll moved the install button: %v to %v", install, after)
	}
	v.NotesRevision++
	tt.Frame()
	if !visible("First release item") || visible("Last release item") {
		t.Fatal("new offer inherited the old notes position")
	}
}
