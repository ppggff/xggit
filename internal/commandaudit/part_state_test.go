package commandaudit

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPartStateHoldsOnlyValues(t *testing.T) {
	for _, item := range []struct{ rel, source, want string }{
		{"internal/historyread/draft.go", `import "xggit/internal/app"; var _ = app.Run`, "imports authority"},
		{"internal/historyread/draft.go", `import git "xggit/internal/gitread"; type Draft struct{ query git.Query }`, "imports authority"},
		{"internal/historyread/draft.go", `import . "xggit/internal/gitread"`, "imports authority"},
		{"internal/readwait/x.go", `import "xggit/internal/gitread"; type Wait struct{ line gitread.BlameLine }`, "imports authority"},
		{"internal/historyread/draft.go", `import "xggit/internal/gitread"; func read(){ gitread.Open("x") }`, "uses authority gitread.Open"},
		{"internal/historyread/draft.go", `import "xggit/internal/gitread"; type State struct{ repo gitread.Repo }`, "uses authority gitread.Repo"},
		{"internal/historyread/draft.go", `import "strconv"; func f(){ strconv.Itoa(1) }`, "uses authority strconv.Itoa"},
		{"internal/historyread/draft.go", `var shared int`, "declares a mutable global"},
		{"internal/historyread/draft.go", `type State struct{ Row int }; func (s *State) Select(row int){ s.Row = row }`, "lets others change State"},
		{"internal/historyread/draft.go", `type State struct{ Target }; type Target struct{}; func (s *State) Select(){}`, "lets others change State"},
		{"internal/historyread/draft.go", `type State struct{ owner *Owner }; type Owner struct{}`, "holds a capability"},
		{"internal/historyread/draft.go", `func (s State) Raw() *State { return &s }`, "holds a capability"},
		{"internal/historyread/draft.go", `type State struct{ done func() }`, "holds a capability"},
		{"internal/historyread/draft.go", `type State struct{ done []func() }`, "holds a capability"},
		{"internal/historyread/draft.go", `func Show(done func()){}`, "holds a capability"},
		{"internal/historyread/draft.go", `func (s *State) Select(){}`, "changes State away from its fields"},
		{"internal/historyread/draft.go", `type State struct{ err error }`, "holds a capability"},
		{"internal/historyread/draft.go", `type State struct{ owner any }`, "holds a capability"},
		{"internal/historyread/draft.go", `type State struct{ owner interface{ Read() } }`, "holds a capability"},
		{"internal/historyread/draft.go", `func start(){ go start() }`, "holds a capability"},
		{"internal/historyread/draft.go", `import "xggit/internal/gitread"; type Draft struct{ repo gitread.Repo }`, "uses authority gitread.Repo"},
		{"internal/historyread/draft.go", `func (d *Draft) Edit(){}`, "changes Draft away from its fields"},
		{"internal/readwait/x.go", `type Wait[S any] struct{ next S }`, "hides a type"},
		{"internal/readwait/x.go", `func Begin[S comparable](next S){}`, "hides a type"},
	} {
		root := t.TempDir()
		writeSource(t, root, "base.go", fixture)
		path := filepath.Join(root, item.rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("package fixture\n"+item.source), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.ContainsFunc(r.Violations, func(v string) bool { return strings.Contains(v, "Part state "+item.want) }) {
			t.Fatal("missed", item.source, r.Violations)
		}
	}
}
