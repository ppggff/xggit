package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestKeyboardBoundaryRejectsBusinessCallbacksNativeLeaksAndRestoreActions(t *testing.T) {
	for _, tc := range []struct{ file, source, want string }{
		{"internal/keyboardui/nested/helper.go", `import "xggit/internal/app";var owner *app.App`, "imports writable owner or executor"},
		{"internal/keyboardui/helper.go", `type Runtime struct{Focus func()}`, "projection or registry leaks authority"},
		{"internal/keyboardui/helper.go", `type Components struct{Owner *App}`, "projection or registry leaks authority"},
		{"internal/keyboardui/helper.go", `func helper(c *ui.Context){_=c.Services}`, "executes outside native registry or command port"},
		{"internal/keyboardui/helper.go", `func helper(){_=ui.ReadBitmapFile}`, "unreviewed SDK entry"},
		{"internal/keyboardui/helper.go", `func helper(client keyboardcommand.Client){client.Press("hidden")}`, "shortcut executes outside native event"},
		{"internal/keyboardview/helper.go", `func(i InputInstall)Positions()[]InputPose{return i.positions}`, "native lifecycle or detached value guard missing"},
		{"internal/keyboardcommand/helper.go", `func Execute(request *UICommandRequest){}`, "API leaks writable authority or callback"},
		{"internal/app/helper.go", `type nativeAlias struct{element ui.Element};type workspaceRuntime struct{hidden nativeAlias}`, "Core retains native input or focus callback"},
		{"internal/app/helper.go", `func helper(c *ui.Context){c.OnShortcut(0,0,func(){a.invokeCommand("x","shortcut",args)})}`, "Core registers native shortcut"},
		{"internal/app/helper.go", `func helper(){a.keyboardUI.FocusInput("key","identity")}`, "native registry use escapes host"},
		{"internal/app/keyboard_host.go", `func(a *App)registerGlobalShortcuts(){keyboardcommand.NewClient(func(key string)bool{a.selected=1;return a.consumeShortcut(f,key)})}`, "command port hides arbitrary Core callback"},
		{"internal/app/keyboard_host.go", `func(a *App)consumeShortcut(f shortcutFrame,key string)bool{return true}`, "original request or restore guard missing"},
		{"internal/app/keyboard_host.go", `func(a *App)installWorkspaceInputReading(){a.invokeCommand("ui.focus","restore",args)}`, "original request or restore guard missing"},
		{"internal/app/keyboard_host.go", `func(a *App)shortcutFrame()shortcutFrame{a.invokeCommand("page.refresh","shortcut",args)}`, "projection executes business"},
		{"internal/app/keyboard_pages.go", `func(a *App)keyboardPlace()keyboard.Place{a.persistPrefs(p)}`, "projection executes business"},
		{"internal/app/keyboard_pages.go", `func(w keyboardWindow)Step()string{w.a.invokeCommand("history.find","shortcut",args)}`, "projection executes business"},
		{"internal/feature/workspace/inputs.go", `func (s InputState)Reported(){dispatch()}`, "input update executes business helper"},
		{"internal/feature/workspace/inputs.go", `func (s InputState)Reported(){delete(s.pending,key)}`, "input update missing"},
		{"internal/app/workspace_recovery.go", `func(w *workspaceRuntime)acceptInputReport(){w.input=w.input.Reported(poses,installed,current,settled)}`, "original request or restore guard missing"},
		{"internal/app/workspace_recovery.go", `func(w *workspaceRuntime)acceptInputReport(){helper(w)}`, "snapshot input installer executes business helper"},
		{"internal/app/keyboard_host.go", `func(a *App)installWorkspaceInputReading(){helper(a)}`, "snapshot input installer executes business helper"},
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
			t.Fatal("review hid keyboard authority", tc.source, Check(r, reviewed(r)))
		}
	}
}
