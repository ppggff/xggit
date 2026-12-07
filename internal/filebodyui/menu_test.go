package filebodyui

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"testing"
	"xggit/internal/filebodyview"
)

func TestNativeOpenMenuCannotAcquireReplacementDocument(t *testing.T) {
	for _, nested := range []bool{false, true} {
		t.Run(map[bool]string{false: "root", true: "nested"}[nested], func(t *testing.T) {
			runtime := New()
			values := filebodyview.Values{Scene: "page", DocumentID: "doc1", Token: "token1", Kind: "source", TextAvailable: true}
			doc := filebodyview.NewDocument(filebodyview.DocumentValues{Source: "original", SourcePath: "a.txt"}, editor.FilePatch{}, nil)
			item := filebodyview.MenuItem{Key: "copy-path", Label: "Copy path"}
			items := []filebodyview.MenuItem{item}
			if nested {
				items = []filebodyview.MenuItem{{Label: "Submenu", Children: items}}
			}
			surface := filebodyview.Surface{Path: "a.txt", BasePath: "a.txt", FileMenuLabel: "Actions", FileMenu: items}
			frame := filebodyview.New(values, filebodyview.Options{}, filebodyview.Reading{}, doc).WithSurface(surface)
			actions := []ReaderAction{}
			tt := ui.NewTester(func(c *ui.Context) {
				report := runtime.Render(c, frame)
				if report.Error != "" {
					t.Fatal(report.Error)
				}
				actions = append(actions, report.Actions...)
			}, 700, 350)
			if err := tt.Click("Actions"); err != nil {
				t.Fatal(err)
			}
			values.DocumentID, values.Token = "doc2", "token2"
			surface.Path, surface.BasePath = "b.txt", "b.txt"
			frame = filebodyview.New(values, filebodyview.Options{}, filebodyview.Reading{}, doc).WithSurface(surface)
			tt.Frame()
			if nested {
				_ = tt.ChooseMenuItem("Submenu", "Copy path")
			} else {
				_ = tt.ChooseMenuItem("Copy path")
			}
			tt.Frame()
			if len(actions) != 0 {
				t.Fatal("old menu acquired replacement authorization", actions)
			}
		})
	}
}
