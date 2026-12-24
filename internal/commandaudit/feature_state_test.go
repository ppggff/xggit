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
