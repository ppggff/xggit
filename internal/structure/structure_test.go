package structure

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"xggit/internal/appsource"
)

//go:embed files.txt
var filesText string

//go:embed fields.txt
var fieldsText string

// Files that still have to move into a feature package. Lower it with every
// file that leaves; it reaches zero when the division is complete.
const unsplit = 233

const root = "../.."

func hostFiles(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(root, "internal/app/*.go"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, path := range paths {
		if !strings.HasSuffix(path, "_test.go") {
			names = append(names, filepath.Base(path))
		}
	}
	return names
}

func tables(t *testing.T) ([]File, []Field) {
	t.Helper()
	files, err := ParseFiles(filesText)
	if err != nil {
		t.Fatal(err)
	}
	fields, err := ParseFields(fieldsText)
	if err != nil {
		t.Fatal(err)
	}
	return files, fields
}

func TestImportDirections(t *testing.T) {
	graph, err := Imports(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, issue := range CheckImports(graph) {
		t.Error(issue)
	}
}

func TestEveryHostFileHasAnOwner(t *testing.T) {
	files, _ := tables(t)
	for _, issue := range CheckFiles(files, hostFiles(t)) {
		t.Error(issue)
	}
	n := 0
	for _, f := range files {
		if f.Kind == "split" {
			n++
		}
	}
	if n != unsplit {
		t.Errorf("%d files still have to move, want %d", n, unsplit)
	}
}

// XGGIT_STRUCTURE_LOWER=1 records counts that went down. It never raises one.
func TestEverySharedFieldHasAnOwner(t *testing.T) {
	files, fields := tables(t)
	host, err := appsource.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("XGGIT_STRUCTURE_LOWER") == "1" {
		lower(t, files, fields, host)
		return
	}
	for _, issue := range slices.Concat(CheckFields(fields, files, host), CheckCalls(files, host), CheckValues(host), CheckStates(host)) {
		t.Error(issue)
	}
}

func lower(t *testing.T, files []File, fields []Field, host *appsource.Package) {
	owners := map[string]string{}
	for _, f := range files {
		owners[f.Name] = f.Owner
	}
	found := Outside(fields, owners, host)
	text := fieldsText
	for _, f := range fields {
		id := f.Struct + "." + f.Name
		if n := found[id]; n < f.Outside {
			row := fmt.Sprintf("%s %s %s %s ", id, f.Owner, f.Class, f.Saved)
			text = strings.Replace(text, fmt.Sprintf("%s%d\n", row, f.Outside), fmt.Sprintf("%s%d\n", row, n), 1)
		}
	}
	if err := os.WriteFile("fields.txt", []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestImportRules(t *testing.T) {
	graph := map[string][]string{
		"xggit/internal/app":            {"xggit/internal/feature/tag", "xggit/internal/cmdkernel", "xggit/internal/featuretest"},
		"xggit/internal/featuretest":    {"xggit/internal/feature", "xggit/internal/cmdkernel", "xggit/internal/cmdexec", "xggit/internal/feature/tag"},
		"xggit/internal/feature/tag":    {"xggit/internal/feature", "xggit/internal/cmdkernel", "xggit/internal/gitread", "xggit/internal/feature/tag/part"},
		"xggit/internal/feature":        {"xggit/internal/cmdkernel", "xggit/internal/cmdexec"},
		"xggit/internal/cmdexec":        {"xggit/internal/cmdkernel", "xggit/internal/feature/tag"},
		"xggit/internal/gitread":        {"strings"},
		"xggit/internal/feature/blame":  {"xggit/internal/feature/tag"},
		"xggit/internal/feature/search": {"xggit/internal/app"},
		"xggit/internal/cmdkernel":      {"xggit/internal/feature", "xggit/internal/cmdexec", "xggit/internal/cmdkernel/part"},
		"xggit/internal/historyread":    {"xggit/internal/cmdkernel"},
		"xggit/internal/viewstate":      {"xggit/internal/cmdkernel/part", "xggit/internal/cmdexec"},
	}
	want := []string{
		"xggit/internal/app must not import xggit/internal/featuretest",
		"xggit/internal/cmdexec must not import xggit/internal/feature/tag",
		"xggit/internal/cmdkernel must not import xggit/internal/cmdexec",
		"xggit/internal/cmdkernel must not import xggit/internal/feature",
		"xggit/internal/feature/blame must not import xggit/internal/feature/tag",
		"xggit/internal/feature/search must not import xggit/internal/app",
		"xggit/internal/featuretest must not import xggit/internal/feature/tag",
		"xggit/internal/historyread must not import xggit/internal/cmdkernel",
		"xggit/internal/viewstate must not import xggit/internal/cmdexec",
		"xggit/internal/viewstate must not import xggit/internal/cmdkernel/part",
	}
	if got := CheckImports(graph); !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestNewFilesFieldsAndWritesAreRefused(t *testing.T) {
	files := []File{{"tag.go", "tag", "split"}, {"app.go", "app", "coordination"}}
	if got := CheckFiles(files, []string{"tag.go", "app.go", "extra.go"}); !slices.Equal(got, []string{"new host file has no owner: extra.go"}) {
		t.Errorf("files %q", got)
	}
	dir := t.TempDir()
	write := func(name, source string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module xggit\n\ngo 1.27\n")
	write("internal/target/target.go", "package target\ntype Target struct { Path string }\nfunc (t *Target) Clear() { t.Path = \"\" }\nfunc (t Target) Text() string { return t.Path }\n")
	write("internal/feature/work/work.go", "package work\ntype Engine struct { Step int }\nfunc (e *Engine) Run() { e.Step++ }\n")
	write("internal/app/tag.go", `package app
import ("xggit/internal/target"; "xggit/internal/feature/work")
type version int
func (v *version) next() { *v++ }
type page struct { tag []string; tagVersion version; target.Target; work work.Engine }
type savedPage struct { Tag []string; Reading *reading }
type reading struct { TagX float32 }
func (p *page) openTag(name string) { p.tag = append(p.tag, name); p.tagVersion.next() }
`)
	table := []Field{{"page", "tag", "tag", "state", "Tag,Reading.TagX", 0}, {"page", "tagVersion", "tag", "runtime", "-", 0}, {"page", "Target", "tag", "state", "-", 0}, {"page", "work", "tag", "runtime", "-", 0}}
	check := func(source string) []string {
		t.Helper()
		write("internal/app/app.go", source)
		host, err := appsource.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		return CheckFields(table, files, host)
	}
	for source, want := range map[string]string{
		"package app\nfunc read(p *page) int { return len(p.tag) + int(p.tagVersion) }\n":           "",
		"package app\nfunc f(p *page) { p.tag = nil }\n":                                            "page.tag is written 1 times outside tag, was 0",
		"package app\nfunc f(p *page) { p.Path = \"\" }\n":                                          "page.Target is written 1 times outside tag, was 0",
		"package app\nfunc f(p *page) { p.Clear() }\n":                                              "page.Target is written 1 times outside tag, was 0",
		"package app\nfunc f(p *page) { p.Target.Clear() }\n":                                       "page.Target is written 1 times outside tag, was 0",
		"package app\nfunc f(p *page) string { return p.Text() }\n":                                 "",
		"package app\ntype App struct{}; type session struct{}; type detailSlot struct{}\n":         "no such shared struct: historyPageState; no such shared struct: pageCollaborationState; no such shared struct: pageQueryState; no such shared struct: pageState",
		"package app\nfunc f(p *page) { p.tag[0] = \"\" }\n":                                        "page.tag is written 1 times outside tag, was 0",
		"package app\nfunc f(p *page) *[]string { return &p.tag }\n":                                "page.tag is written 1 times outside tag, was 0",
		"package app\nfunc f(p *page) { p.tagVersion.next() }\n":                                    "page.tagVersion is written 1 times outside tag, was 0",
		"package app\nfunc f(p *page) { for _, p.tag[0] = range []string{} {} }\n":                  "page.tag is written 1 times outside tag, was 0",
		"package app\nfunc f() *page { return &page{tag: nil} }\n":                                  "page.tag is written 1 times outside tag, was 0",
		"package app\nfunc f(p *page) { clear(p.tag) }\n":                                           "page.tag is written 1 times outside tag, was 0",
		"package app\nfunc f(p *page) { copy([]string{}, p.tag) }\n":                                "",
		"package app\nfunc f(p *page) { p.work.Run(); r := p.work.Run; r() }\n":                     "",
		"package app\nfunc f(p *page) { p.work.Step++ }\n":                                          "page.work is written 1 times outside tag, was 0",
		"package app\nfunc f(p, q *page) { q.work = p.work }\n":                                     "page.work is written 1 times outside tag, was 0",
		"package app\nfunc f(p *page) { w := &p.work; w.Run() }\n":                                  "page.work is written 1 times outside tag, was 0",
		"package app\ntype session struct { extra int }\n":                                          "new shared field has no owner: session.extra",
		"package app\nfunc f(p *page) { p.tag = nil }\nfunc g(p *page) { p.tag, _ = nil, false }\n": "page.tag is written 2 times outside tag, was 0",
	} {
		got := strings.Join(check(source), "; ")
		if got != want {
			t.Errorf("%s got %q, want %q", source, got, want)
		}
	}
	table[1].Saved, table[1].Owner = "Reading.Missing", "tags"
	table[0].Class = "derived"
	got := check("package app\n")
	want := []string{
		"no such saved field: page.tagVersion Reading.Missing",
		"page.tagVersion is written 1 times outside tags, was 0",
		"saves what a computation provides: page.tag",
		"unknown owner: page.tagVersion tags",
	}
	if !slices.Equal(got, want) {
		t.Errorf("table errors %q", got)
	}
}

func TestValuesAreReplacedNotChanged(t *testing.T) {
	dir := t.TempDir()
	write := func(name, source string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module xggit\n\ngo 1.27\n")
	write("internal/target/target.go", "package target\ntype Target struct { Path string; Names []string }\nfunc (t *Target) Clear() { t.Path = \"\" }\ntype Repo struct { Head string }\nfunc (r *Repo) Read() {}\n")
	write("internal/app/state.go", `package app
import "xggit/internal/target"
type pageState struct { mode int; repo *target.Repo; target.Target }
type page struct { pageState; row int }
func (s pageState) withMode(mode int) pageState { s.mode = mode; return s }
func (s pageState) withPath(path string) pageState { s.Target.Path, s.Names = path, append([]string(nil), s.Names...); s.Clear(); return s }
`)
	for source, want := range map[string]string{
		`func f(p *page) { p.pageState = p.withMode(1); p.row++; p.repo.Read() }`:       "",
		`func f(p, q *page) { q.pageState, q.row = p.pageState.withMode(1), p.mode }`:   "",
		`func f(p *page) *page { return &page{pageState: pageState{mode: p.mode}} }`:    "",
		`func f(p *page) { p.mode = 1 }`:                                                "app.go:2 writes pageState.mode in place",
		`func f(p *page) { p.pageState.mode++ }`:                                        "app.go:2 writes pageState.mode in place",
		`func f(p *page) { p.Path = "" }`:                                               "app.go:2 writes pageState.Target in place",
		`func f(p *page) { p.Target.Path = "" }`:                                        "app.go:2 writes pageState.Target in place",
		`func f(p *page) { p.Names[0] = "" }`:                                           "app.go:2 writes pageState.Target in place",
		`func f(p *page) { p.Clear() }`:                                                 "app.go:2 writes pageState.Target in place",
		`func f(p *page) *int { return &p.mode }`:                                       "app.go:2 writes pageState.mode in place",
		`func f(p *page) *pageState { return &p.pageState }`:                            "app.go:2 points to pageState",
		`func f(p *page) { s := p.pageState; s.mode = 1; p.pageState = s }`:             "app.go:2 writes pageState.mode in place",
		`func (s *pageState) setMode() { s.mode = 1 }`:                                  "app.go:2 changes pageState through a pointer: setMode; app.go:2 writes pageState.mode in place",
		`func (s pageState) withMark(p *page) { p.mode = 1 }`:                           "app.go:2 writes pageState.mode in place",
		`func (s pageState) withName() pageState { s.Names[0] = "x"; return s }`:        "app.go:2 writes pageState.Target in place",
		`func (s pageState) withNone() pageState { clear(s.Names); return s }`:          "app.go:2 writes pageState.Target in place",
		`func (s pageState) withHead() pageState { s.repo.Head = ""; return s }`:        "app.go:2 writes pageState.repo in place",
		`func f(p *page) { p.withMode(1) }`:                                             "app.go:2 drops the changed pageState",
		`func f(p *page) { _ = p.withMode(1) }`:                                         "app.go:2 drops the changed pageState",
		`func (p *page) read() { p.row = 1; (*page).read(p); for p.mode = range 2 {} }`: "app.go:2 writes pageState.mode in place",
	} {
		write("internal/app/app.go", "package app\n"+source+"\n")
		host, err := appsource.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(CheckValues(host), "; "); got != want {
			t.Errorf("%s got %q, want %q", source, got, want)
		}
	}
}

func TestFeatureStatesHaveNoWritableFields(t *testing.T) {
	dir := t.TempDir()
	write := func(name, source string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module xggit\n\ngo 1.27\n")
	write("internal/app/app.go", "package app\nimport \"xggit/internal/feature/box\"\nvar State struct{ Open bool }\nvar _ box.Window\n")
	for source, want := range map[string]string{
		"type State struct { open bool; window Window }":                               "",
		"type Other struct { Window }":                                                 "",
		"type State struct { Size int }":                                               "box.State.Size can be written outside the feature",
		"type content struct { Window; n int }; type State struct { content }":         "box.State.Open can be written outside the feature; box.State.Window can be written outside the feature",
		"type content struct { Size int }; type State struct { *content; window int }": "box.State.Size can be written outside the feature",
	} {
		write("internal/feature/box/box.go", "package box\ntype Window struct { Open bool }\n"+source+"\n")
		host, err := appsource.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(CheckStates(host), "; "); got != want {
			t.Errorf("%s: %q", source, got)
		}
	}
}

func TestPartsOfAPageUseNothingOfEachOther(t *testing.T) {
	dir := t.TempDir()
	write := func(name, source string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module xggit\n\ngo 1.27\n")
	write("internal/app/history.go", "package app\ntype page struct { row int }\ntype choice struct { id string }\nconst limit = 3\nfunc selected(p *page) int { return p.row }\nfunc (p *page) step() { p.row++ }\n")
	write("internal/app/open.go", "package app\nfunc open(p *page) { p.step(); selected(p) }\n")
	write("internal/app/values.go", "package app\nfunc short(id string) string { return id }\n")
	files := []File{{"history.go", "history", "split"}, {"open.go", "app", "coordination"}, {"values.go", "page", "split"}, {"body.go", "body", "split"}, {"mount.go", "body", "mount"}, {"more.go", "history", "split"}}
	for _, c := range []struct{ file, source, want string }{
		{"body.go", `func f() { open(nil); short("") }`, ""},
		{"body.go", `func f(v struct{ row int }) int { return v.row }`, ""},
		{"body.go", `func f() { _ = selected }`, "body.go uses selected of history"},
		{"body.go", `var f choice`, "body.go uses choice of history"},
		{"body.go", `func f() int { return limit }`, "body.go uses limit of history"},
		{"body.go", `type own struct{ page }; func f(o *own) { o.step() }`, "body.go uses page of history; body.go uses step of history"},
		{"mount.go", `func f(p *page) { p.step() }`, ""},
		{"more.go", `func f(p *page) { p.step() }`, ""},
	} {
		write("internal/app/"+c.file, "package app\n"+c.source+"\n")
		host, err := appsource.Load(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(CheckCalls(files, host), "; "); got != c.want {
			t.Errorf("%s got %q, want %q", c.source, got, c.want)
		}
		if err := os.Remove(filepath.Join(dir, "internal/app", c.file)); err != nil {
			t.Fatal(err)
		}
	}
}
