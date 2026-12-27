package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xggit/internal/appsource"
)

// pageKindModule is a small application with a table of page kinds.
func pageKindModule(t *testing.T, extra string) []*appsource.Package {
	t.Helper()
	root := t.TempDir()
	for file, text := range map[string]string{
		"go.mod":                    "module xggit\n\ngo 1.27\n",
		"internal/pagekind/kind.go": "package pagekind\ntype Kind string\nconst (\n\tTag Kind = \"tag\"\n\tTodo Kind = \"todo\"\n)\nvar table = map[Kind]int{Tag: 1}\n",
		pageKindFile: `package app
import "xggit/internal/pagekind"
type App struct{ page *page }
type page struct{ kind pagekind.Kind }
type pageBehavior struct {
	ready, settled func(*page) bool
	refresh func(*App, *page)
	restore func(*App, *page)
}
func (a *App) current() *page { return a.page }
func behaviorOf(kind pagekind.Kind) pageBehavior {
	v := pageBehavior{settled: always}
	switch kind {
	case pagekind.Tag:
		v = tagBehavior()
		v.restore = (*App).restoreTag
	case pagekind.Todo:
		v.ready, v.refresh = always, (*App).refreshTodo
	}
	return v
}
func tagBehavior() pageBehavior { return pageBehavior{ready: always, refresh: (*App).refreshTag} }
func always(*page) bool { return true }
func (a *App) refreshTag(p *page) { a.current() }
func (a *App) refreshTodo(p *page) {}
func (a *App) restoreTag(p *page) {}
func (a *App) refreshPage(p *page) { behaviorOf(p.kind).refresh(a, p) }
`,
		"internal/app/extra.go": "package app\nimport (\n\t\"context\"\n\t\"xggit/internal/pagekind\"\n)\nvar _ context.Context\nvar _ pagekind.Kind\n" + extra,
	} {
		path := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	packages, err := appsource.LoadOwned(root)
	if err != nil {
		t.Fatal(err)
	}
	return packages
}

func TestPageKindsStayInTheirTables(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{"_ = p.kind == pagekind.Tag", ""},
		{"other:=&page{}; _ = p.kind==pagekind.Tag || other.kind==pagekind.Todo", ""},
		{"_ = p.kind == pagekind.Tag || p.kind == pagekind.Todo", "groups page kinds outside their table"},
		{"_ = pagekind.Todo != p.kind && (p == nil || p.kind != pagekind.Tag)", "groups page kinds outside their table"},
		{"if p.kind == pagekind.Tag && p!=nil || p.kind == pagekind.Todo {}", "groups page kinds outside their table"},
		{"if p.kind == pagekind.Tag {} else if p.kind == pagekind.Todo {}", "groups page kinds outside their table"},
		{"_ = string(p.kind)", ""},
		{"seen := map[pagekind.Kind]bool{}; seen[p.kind] = true", ""},
		{"p.kind = pagekind.Kind(\"tag\")", "written as text \"tag\""},
		{"_ = p.kind == \"tag\"", "written as text \"tag\""},
		{"const mine pagekind.Kind = \"mine\"", "written as text \"mine\""},
		{"_ = string(p.kind) == \"tag\"", "compared as text"},
		{"other := \"tag\"; _ = other != string(p.kind)", "compared as text"},
		{"switch p.kind { case pagekind.Tag: }", "branches outside its table"},
		{"switch string(p.kind) { case \"tag\": }", "branches outside its table"},
		{"switch any(p.kind) { case pagekind.Tag: }", "branches outside its table"},
		{"switch { case p.kind == pagekind.Tag: case p.kind == pagekind.Todo: }", "branches outside its table"},
		{"switch { case p.kind == pagekind.Tag: case p == nil: }", ""},
		{"_ = map[pagekind.Kind]int{pagekind.Tag: 1}", "gains another table"},
		{"_ = behaviorOf(p.kind).ready(p)", ""},
		{"behaviorOf(p.kind).refresh(a, p)", "runs its refresh outside refreshPage"},
		{"run := behaviorOf(p.kind).restore; run(a, p)", "runs its restore outside continueRestoredPageRead"},
		{"a.refreshTag(p)", "goes around its table with refreshTag"},
		{"run := (*App).refreshTodo; run(a, p)", "goes around its table with refreshTodo"},
	} {
		var r Report
		checkPageKinds(&r, pageKindModule(t, "func (a *App) sample(p *page) { "+tc.body+" }\n"))
		if got := strings.Join(r.Violations, "\n"); tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
			t.Errorf("%s\n got %q\nwant %q", tc.body, got, tc.want)
		}
	}
}

// A worker that uses one ability is checked against the functions of that
// ability only. Reading the table by itself runs none of them.
func TestPageTargetsFollowTheAbilityThatIsUsed(t *testing.T) {
	for _, tc := range []struct {
		body string
		want bool
	}{
		{"_ = behaviorOf(p.kind)", false},
		{"behaviorOf(p.kind).ready(p)", false},
		{"behaviorOf(p.kind).refresh(a, p)", true},
		{"v := behaviorOf(p.kind); run := v.refresh; run(a, p)", true},
		{"a.refreshPage(p)", true},
	} {
		var r Report
		checkPageTargets(&r, pageKindModule(t, "func (a *App) worker(p *page) func(context.Context) (func(), error) {\n\treturn func(context.Context) (func(), error) { "+tc.body+"; return nil, nil }\n}\n"))
		if got := strings.Contains(strings.Join(r.Violations, "\n"), "App.refreshTag obtains App.current"); got != tc.want {
			t.Error(tc.body, "found", got, r.Violations)
		}
	}
}
