package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCommandReadingRejectsCoreNativeAndDuplicateState(t *testing.T) {
	for _, tc := range []struct{ path, source, want string }{
		{"internal/app/helper.go", `import e "github.com/egoist/mygo/ui/editor";type hidden e.State`, "Core retains native reader capability"},
		{"internal/app/helper.go", `import . "github.com/egoist/mygo/ui/editor";type hidden State`, "Core imports hidden native reader namespace"},
		{"internal/app/helper.go", `type readerMount struct{hidden nativeAlias}`, "model retains native or duplicate reading"},
		{"internal/app/helper.go", `type readerIntent struct{resolve func()(*readerMount,error)}`, "model retains native or duplicate reading"},
		{"internal/app/helper.go", `type uiCommandPanel struct{retainedReading *editor.ReadingState}`, "retired native model or duplicate state returned"},
		{"internal/app/helper.go", `type commandText struct{reading editor.ReadingState}`, "model retains native or duplicate reading"},
		{"internal/app/helper.go", `func definitionEditorState(){}`, "retired native model or duplicate state returned"},
		{"internal/commandui/helper.go", `type BodyReading struct{Version uint64}`, "duplicate content version returned"},
		{"internal/commandview/helper.go", `type SourceOutcome struct{Version uint64}`, "duplicate content version returned"},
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
			t.Fatal("review hid command reading authority", r.Violations)
		}
	}
}
