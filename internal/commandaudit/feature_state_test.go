package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"xggit/internal/appsource"
)

func TestFeatureStateIsPlainData(t *testing.T) {
	judge := func(source string) string {
		t.Helper()
		root := t.TempDir()
		for name, text := range map[string]string{
			"go.mod":                            "module xggit\n\ngo 1.27\n",
			"internal/store/store.go":           "package store\nimport \"sync\"\ntype Store struct { mu sync.Mutex; rows []Row }\ntype Row struct { Name string; Detail *Detail }\ntype Detail struct { Text []byte }\n",
			"internal/feature/sample/sample.go": "package sample\nimport (\"context\"; \"time\"; \"xggit/internal/store\")\nvar _ context.Context; var _ time.Time; var _ store.Row\ntype Host interface { Closing() bool }\ntype Component interface { Drawn() bool }\ntype Size struct { Width int }\n" + source,
		} {
			path := filepath.Join(root, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		packages, err := appsource.LoadOwned(root)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		checkFeatureState(&r, packages)
		return strings.Join(r.Violations, "\n")
	}
	for _, source := range []string{
		"type State struct{ keys map[string][]byte };func(s State) Keys()map[string][]byte{return s.keys}",
		"type State struct{ keys map[string][]byte };func(s State) Key()[]byte{return (s.keys)[\"one\"]}",
		"type private struct{ rows []int };func(p *private) Rows()[]int{return p.rows[:]}",
		"type Rows []int;type State struct{ rows Rows };func(s State) Rows() []int{return []int(s.rows)}",
	} {
		if !strings.Contains(judge(source), "returns writable storage") {
			t.Errorf("caller can change feature data: %s", source)
		}
	}
	if got := judge("type State struct{ rows []int };func(s State) Rows()[]int{return append([]int(nil),s.rows...)}"); got != "" {
		t.Error(got)
	}
	const state, engine = "type State struct { %s }\ntype Engine struct { State State }\n", "type State struct { open bool }\ntype content struct { rows []store.Row }\ntype Engine struct { State State; %s }\n"
	for _, c := range []struct{ form, field string }{
		{state, "Owner *Engine"}, {state, "Open bool"}, {state, "leak *store.Store"}, {state, "pending func()"}, {state, "hidden any"},
		{state, "host Host"}, {state, "done chan bool"}, {state, "calls map[string]func()"}, {state, "nested struct { calls []func() }"}, {state, "ctx context.Context"},
		{state, "cancel context.CancelFunc"}, {state, "address uintptr"},
		{engine, "held Host"}, {engine, "pending func()"}, {engine, "hidden any"}, {engine, "Shared map[string]string"}, {engine, "calls []func()"},
		{engine, "done chan bool"}, {engine, "cancel context.CancelFunc"}, {engine, "content struct { pending func() }"},
	} {
		if judge(strings.Replace(c.form, "%s", c.field, 1)) == "" {
			t.Error("accepted", c.field)
		}
	}
	if judge("type content struct { store *store.Store }\ntype Engine struct { content content }\n") == "" {
		t.Error("accepted content that keeps the store")
	}
	for _, source := range []string{
		"func (s *State) Show() { s.open = true }", "var last int", "var last = 1\nfunc Show() { last++ }", "var last = 1\nfunc Show() { last = 2 }",
		"var names = map[string]bool{}\nfunc Show() { names[``] = true }", "var names = map[string]bool{}\nfunc Show() { clear(names) }",
		"var size = Size{}\nfunc Show() { size.Width = 2 }", "var size = Size{}\nfunc Show() *Size { return &size }",
		"var rows = []int{1}\nfunc Show() { for _, rows[0] = range rows {} }", "var rows = []int{1}\nfunc Show() []int { copy(rows[:1], rows); return nil }",
	} {
		if judge("type State struct { open bool }\n"+source+"\n") == "" {
			t.Error("accepted", source)
		}
	}
	if issues := judge("type State struct { open bool }\nfunc (s *State) put() { s.open = true }\nfunc (s State) Shown() State { s.put(); return s }\nvar names = map[string]bool{}\nfunc Show() bool { names := map[string]bool{}; names[``] = true; return names[``] }\n"); issues != "" {
		t.Error("refused a changed copy or a constant table", issues)
	}
	if judge("type State struct { open bool }\ntype Engine map[string]State\n") == "" {
		t.Error("accepted an engine that is no structure")
	}
	for _, c := range []struct{ form, field string }{
		{state, "read time.Time; age time.Duration; rows []store.Row; sizes map[string]Size; next *State"},
		{engine, "content content; store *store.Store; drawn Component; names map[string]string; polled time.Time"},
	} {
		if issues := judge(strings.Replace(c.form, "%s", c.field, 1)); issues != "" {
			t.Error("refused", c.field, issues)
		}
	}
}

func TestGenericStateInspectsConcreteRecords(t *testing.T) {
	for _, tc := range []struct {
		source  string
		refused bool
	}{
		{"type local = sample.State[record]; type record struct{pages []string}", false},
		{"type local = sample.State[record]; type record struct{page *saved}; type saved struct{refresh func()}", true},
		{"type safe = sample.State[int]; type unsafe = sample.State[map[string]any]", true},
		{"var inferred=sample.With(func(){})", true},
		{"type generic[T any] struct{stack sample.State[T]}", true},
		{"var _ = sample.Any", true},
	} {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "go.mod"), "module xggit\n\ngo 1.27\n")
		writeFile(t, filepath.Join(root, "internal/feature/sample/sample.go"), `package sample
 type State[T any] struct {records []T}
 func With[T any](v T) State[T]{return State[T]{records:[]T{v}}}
 const Any=0`)
		writeFile(t, filepath.Join(root, "internal/app/host.go"), "package app\nimport \"xggit/internal/feature/sample\"\n"+tc.source)
		packages, err := appsource.LoadOwned(root)
		if err != nil {
			t.Fatal(err)
		}
		var r Report
		checkFeatureState(&r, packages)
		if (len(r.Violations) > 0) != tc.refused {
			t.Error(tc.source, r.Violations)
		}
	}
}
