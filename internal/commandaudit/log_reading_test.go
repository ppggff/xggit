package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLogReadingRejectsNativeAliasesAndRestoreExecution(t *testing.T) {
	for _, tc := range []struct{ path, source, want string }{
		{"internal/feature/logs/state.go", `import "github.com/egoist/mygo/ui/editor";type State struct{readers map[string]*editor.State}`, "feature reaches the native component editor.State"},
		{"internal/feature/logs/state.go", `import "xggit/internal/stdreader";type State struct{reader stdreader.State}`, "unreviewed standard UI adapter capability: internal/feature/logs/state.go:State"},
		{"internal/feature/logs/state.go", `import "xggit/internal/logui";type State struct{component *logui.Runtime}`, "feature reaches the native component logui.Runtime"},
		{"internal/feature/logs/state.go", `import e "github.com/egoist/mygo/ui/editor";func helper(){_=e.State{}}`, "package is reviewed by its own name"},
		{"internal/app/helper.go", `func diagnosticEditor(){}`, "retired native reader returned"},
		{"internal/feature/logs/state.go", `func(s State)restored(v Saved)State{start(s);return s}`, "restoring or following starts something"},
		{"internal/feature/logs/engine.go", `func(l *Engine)Restore(v Saved){l.Resume(h)}`, "restoring or following starts something"},
		{"internal/feature/logs/component.go", `func(l *Engine)installTextReading(v logui.BodyReading)error{return nil}`, "loses identity or range guard"},
		{"internal/feature/logs/view.go", `func(l *Engine)Resolve(h Host,p Panel,action logui.Action)(Action,error){return Action{},nil}`, "loses identity or range guard"},
		{"internal/feature/logs/component.go", `func(l *Engine)installTextReading(v logui.BodyReading)error{l.mounted=mounted{};return nil}`, "position changes more than the state"},
		{"internal/feature/body/reader.go", `import e "github.com/egoist/mygo/ui/editor";var _ e.State`, "text commands reach the native reader"},
		{"internal/app/reader_pages.go", `import e "github.com/egoist/mygo/ui/editor";var _ e.State`, "text commands reach the native reader"},
		{"internal/readingcontrol/reading.go", `func Placed(chosen,seen ReadingState)ReadingState{chosen.Find=seen.Find;return chosen}`, "position writes what the user chose"},
		{"internal/readingcontrol/reading.go", `func Placed(chosen,seen ReadingState)ReadingState{return seen}`, "position replaces what the user chose"},
		{"internal/readingcontrol/reading.go", `func Placed(chosen,seen ReadingState)ReadingState{chosen.X=start(seen);return chosen}`, "position calls a helper"},
		{"internal/readingcontrol/reading.go", `func Placed(chosen,seen ReadingState)ReadingState{chosen.Selections=seen.Selections;return chosen}`, "position shares its selection"},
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
