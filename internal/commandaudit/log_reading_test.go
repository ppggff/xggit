package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogReadingRejectsNativeAliasesAndRestoreExecution(t *testing.T) {
	for _, tc := range []struct{ path, source, want string }{
		{"internal/app/diagnostics.go", `type diagnosticState struct{hidden nativeAlias}`, "state retains native reader or hidden alias"},
		{"internal/app/diagnostics.go", `type diagnosticState struct{readers map[string]*editor.State}`, "state retains native reader or hidden alias"},
		{"internal/app/diagnostic_detail.go", `import e "github.com/egoist/mygo/ui/editor";func helper(){_=e.State{}}`, "Core constructs or retains native reader"},
		{"internal/app/helper.go", `func diagnosticEditor(){}`, "retired native reader returned"},
		{"internal/app/log_presentation.go", `func(a *App)restoreLogView(v savedLogView){a.invokeCommand("diagnostics.find","restore",args)}`, "snapshot replays business actions"},
		{"internal/app/log_presentation.go", `func(a *App)restoreLogView(v savedLogView){hidden(a)}`, "snapshot replays business actions"},
		{"internal/logui/helper.go", `import "xggit/internal/readingcontrol";func helper(){_=readingcontrol.NewText}`, "UI imports authority"},
	} {
		root := t.TempDir()
		writeSource(t, root, "base.go", fixture)
		path := filepath.Join(root, tc.path)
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
			t.Fatal("review hid log reader authority", r.Violations)
		}
	}
}
