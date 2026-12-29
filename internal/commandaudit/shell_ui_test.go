package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestShellBoundaryRejectsWritableOwnersCallbacksAndSlotEscapes(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/shellui/nested/helper.go", `import "xggit/internal/app";var owner *app.App`, "imports writable owner or executor"},
		{"internal/shellui/helper.go", `func New(callback func())*Runtime{return nil}`, "API leaks writable authority or callback"},
		{"internal/shellui/helper.go", `type Runtime struct{Owner *App}`, "projection or report leaks authority"},
		{"internal/shellui/helper.go", `func helper(c *ui.Context){_=c.Services}`, "executes outside semantic report"},
		{"internal/shellui/helper.go", `func helper(){_=ui.ReadBitmapFile}`, "unreviewed SDK entry"},
		{"internal/shellui/helper.go", `func helper(c *ui.Context){title:=ui.Row(c).DragWindow();_,_,_=title.PointerPosition()}`, "pointer tracking competes with window drag"},
		{"internal/shellview/helper.go", `func(h Header)Repositories()[]Repository{return h.repositories}`, "native scope or detached value guard missing"},
		{"internal/app/helper.go", `import "xggit/internal/shellui";var leaked shellui.Slots`, "native component import escapes assembly owners"},
		{"internal/app/helper.go", `type App struct{titleActions []toolbarAction}`, "retired native owner or UI helper returned"},
		{"internal/app/shell_host.go", `func(a *App)shellView(c *ui.Context){a.saved=slots.Content}`, "slot escapes immediate assembly"},
		{"internal/app/shell_host.go", `func(a *App)shellView(c *ui.Context){slots.Content.Children(func(){a.selected=1})}`, "slot closure writes business state"},
		{"internal/app/shell_host.go", `func(a *App)shellView(c *ui.Context){slots.Content.Children(func(){a.loadFiles(p)})}`, "slot closure executes business helper"},
		{"internal/feature/presentation/header.go", `func project(){owner.ExecuteUICommand(req)}`, "projection executes business"},
		{"internal/feature/panels/status.go", `func project(){owner.ExecuteUICommand(req)}`, "projection executes business"},
		{"internal/feature/activity/progress.go", `func project(){owner.ExecuteUICommand(req)}`, "projection executes business"},
		{"internal/feature/workspace/unavailable.go", `func project(){owner.ExecuteUICommand(req)}`, "projection executes business"},
		{"internal/app/shell_header_host.go", `func(a *App)projectShellHeader(c *ui.Context,width float32){a.ExecuteUICommand(req)}`, "projection executes business"},
		{"internal/app/shell_header_host.go", `func(a *App)consumeShellHeader(f shellHeaderFrame,r shellui.Report)error{return nil}`, "original target guard missing"},
	} {
		root := t.TempDir()
		writeSource(t, root, "base.go", fixture)
		path := filepath.Join(root, tc.file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package fixture\n"+tc.source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.Join(Check(r, reviewed(r)), "\n"), tc.want) {
			t.Fatal("review hid shell authority", tc.source, Check(r, reviewed(r)))
		}
	}
}
