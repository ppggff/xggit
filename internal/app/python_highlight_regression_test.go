package app

import "xggit/internal/stdreader"

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"testing"
)

func TestPythonInterpolatedStringInReadingViews(t *testing.T) {
	old := "message = f'{value}'\n"
	next := "message = rf'{other}'\n"
	for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
		d := &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer(old), New: editor.NewBuffer(next), Layout: layout}}
		d.Old.SetLanguage(editor.LanguageFor("config.py"))
		d.New.SetLanguage(editor.LanguageFor("config.py"))
		tt := ui.NewTester(func(c *ui.Context) { stdreader.DiffView(c, d).Fill() }, 800, 400)
		tt.Frame()
		saved := d.SnapshotReading()
		d.RestoreReading(saved)
		tt.Frame()
	}
	st := textCode("config.py", []byte(next))
	tt := ui.NewTester(func(c *ui.Context) { stdreader.View(c, st).Fill() }, 800, 400)
	tt.Frame()
}
