package app

import "xggit/internal/stdreader"

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

func TestDiffSeparatorWheelAndSymmetricInsets(t *testing.T) {
	for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
		for _, target := range []string{"padding", "arrow", "all", "header"} {
			for _, wheel := range []bool{false, true} {
				t.Run(fmt.Sprint(layout, "/", target, "/wheel=", wheel), func(t *testing.T) {
					a, p := dynamicFixture(t, layout)
					tt := ui.NewTester(func(c *ui.Context) { renderFileBodyTextFixture(t, c, a, p, nil) }, 1000, 160)
					header := "@@ -78,7 +78,7 @@ func first()"
					role, label := ui.RoleGroup, header
					switch target {
					case "header":
						role = ui.RoleText
					case "arrow":
						role, label = ui.RoleButton, "展开上方 20 行"
					case "all":
						role, label = ui.RoleButton, "展开上方全部隐藏行"
					}
					node, ok := tt.AccessByRole(role, label)
					rect := node.Bounds
					if !ok || rect.W <= 0 || rect.H <= 0 {
						t.Fatal("missing visible target", role, label, rect)
					}
					x, y := rect.X+rect.W/2, rect.Y+rect.H/2
					if target == "padding" {
						x, y = rect.X+2, rect.Y+2
					}
					if wheel {
						tt.Wheel(x, y, 0, 80)
						tt.Advance(time.Second)
					} else {
						tt.Scroll(x, y, 0, 80)
					}
					tt.Frame()
					reading := p.fileBodyReadingValue().Diff
					if reading.Sides[1].Y <= 0 {
						t.Fatal("wheel blocked", reading)
					}
					if layout == editor.DiffSplit && (reading.Sides[0].Y != reading.Y || reading.Sides[1].Y != reading.Y) {
						t.Fatal("split scroll desynchronized", reading)
					}
					if len(reading.Revealed) != 0 {
						t.Fatal("wheel expanded a region")
					}
				})
			}
		}
	}
}

func TestDiffFullFileMenuUsesCommands(t *testing.T) {
	a, _, p := operationFixture(t)
	setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{}})
	setBodyFullPatchFixture(p, fullDiffFixture(t))
	a.configurePageDiff(p)
	installFileBodyFixture(p, fullDiffFixture(t), compactDiffFixture(t))
	tt := ui.NewTester(func(c *ui.Context) { a.fileView(c, a.current(), p) }, 700, 400)
	toggle := func() {
		t.Helper()
		if err := tt.Click("文件操作"); err != nil {
			t.Fatal(err)
		}
		if err := tt.ChooseMenuItem("全文"); err != nil {
			t.Fatal(err)
		}
	}
	toggle()
	if !a.diffUIState(p).Expanded {
		t.Fatal("full-file item did not dispatch")
	}
	tt.Frame()
	toggle()
	if a.diffUIState(p).Expanded {
		t.Fatal("collapse item did not dispatch")
	}
}

func TestDiffContextMovedToViewMenu(t *testing.T) {
	a, _, p := operationFixture(t)
	setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{}})
	setBodyFullPatchFixture(p, fullDiffFixture(t))
	a.configurePageDiff(p)
	installFileBodyFixture(p, fullDiffFixture(t), compactDiffFixture(t))
	tt := ui.NewTester(func(c *ui.Context) { a.fileView(c, a.current(), p) }, 700, 400)
	if _, ok := tt.Find("3 行"); ok {
		t.Fatal("context selector still in toolbar")
	}
	if err := tt.Click("文件操作"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Diff 上下文", "20 行"); err != nil {
		t.Fatal(err)
	}
	if a.pageDiffContext(p) != "20" {
		t.Fatal("menu did not share command implementation")
	}
	for _, key := range []string{"diff-all-above", "diff-all-below", "diff-collapse"} {
		if appIcons[key] == appIcons["diff-full"] {
			t.Fatal("ambiguous icon", key)
		}
	}
}

func TestDiffExpandEdgeValidation(t *testing.T) {
	a, p := dynamicFixture(t, editor.DiffUnified)
	for _, args := range []string{`{"direction":"all","edge":"above"}`, `{"region":"0","direction":"all","edge":"left"}`} {
		if r := a.ExecuteUICommand(a.pageCommandRequest("diff.expand", args)); r.Status == "completed" {
			t.Fatal("invalid anchor accepted", args)
		}
	}
	if r := a.ExecuteUICommand(a.pageCommandRequest("diff.expand", `{"region":"0","direction":"all","edge":"above"}`)); r.Status != "completed" {
		t.Fatal(r)
	}
	saved := p.fileBodyReadingValue().Diff
	_, q := dynamicFixture(t, editor.DiffUnified)
	restoreBodyDiffFixture(q, saved)
	if len(q.fileBodyReadingValue().Diff.Revealed) != len(saved.Revealed) {
		t.Fatal("anchor command reading not restored")
	}
}
