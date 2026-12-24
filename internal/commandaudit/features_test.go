package commandaudit

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleFeature = `package sample
import ("xggit/internal/cmdexec"; "xggit/internal/feature")
const StateID feature.StateID = "sample"
const rules feature.AvailabilityID = "sample-open"
func Feature() feature.Feature[Host] { return feature.Feature[Host]{Commands: []feature.Command[Host]{feature.NewCommand(feature.Definition{ID: "sample.open", Title: "Open", Admission: feature.AdmitResolved, Availability: rules, State: StateID, Result: feature.ResultAuxiliary}, prepare)}} }
`

const sampleSupport = `package feature
const AdmitResolved Admission = "resolved-target"
const ResultAuxiliary ResultID = "auxiliary"
`

const sampleList = `package app
import ("xggit/internal/feature"; "xggit/internal/feature/sample")
func registeredFeatures() []registeredFeature { return []registeredFeature{bindFeature(sample.Feature(), func(a *App) sample.Host { return nil })} }
`

func scanFeature(t *testing.T, files map[string]string) (Report, string) {
	t.Helper()
	root := t.TempDir()
	for file, source := range map[string]string{
		"internal/app/command_registry.go":  "package app\nconst undoNone commandUndo = \"none\"\n",
		"internal/feature/command.go":       sampleSupport,
		"internal/feature/sample/sample.go": sampleFeature,
		"internal/app/features.go":          sampleList,
	} {
		if files[file] == "" {
			files[file] = source
		}
	}
	for file, source := range files {
		path := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	return r, strings.Join(r.Violations, "\n")
}

func TestFeatureCommandsAreInventoriedWithTheirContracts(t *testing.T) {
	r, issues := scanFeature(t, map[string]string{})
	if issues != "" || len(r.Commands) != 1 {
		t.Fatal(issues, r.Commands)
	}
	if c := r.Commands[0]; c.ID != "sample.open" || c.Title != "Open" || c.Handler != "feature:sample.open" || c.Admission != "resolved-target" || c.Undo != "none" || c.Availability != "sample-open" || c.State != "sample" || c.Result != "auxiliary" {
		t.Fatal(c)
	}
	reviewedFeature := false
	for _, f := range r.Functions {
		reviewedFeature = reviewedFeature || f.Key == "internal/feature/sample/sample.go:Feature" && f.Boundary == "execution"
	}
	if !reviewedFeature {
		t.Fatal("feature commands escape function review")
	}
}

func TestEveryFunctionOfAFeatureIsReviewed(t *testing.T) {
	r, _ := scanFeature(t, map[string]string{"internal/feature/sample/state.go": "package sample\nfunc (s State) WithOpen(v bool) State { s.open = v; return s }"})
	for _, f := range r.Functions {
		if f.Key == "internal/feature/sample/state.go:State.WithOpen" && f.Boundary == "execution" {
			return
		}
	}
	t.Fatal("a file without commands escapes function review", r.Functions)
}

func TestFeatureCommandsCannotBypassTheListOrTheDeclaration(t *testing.T) {
	declare := func(old, new string) string { return strings.Replace(sampleFeature, old, new, 1) }
	for _, tc := range []struct{ file, source, want string }{
		{"internal/app/features.go", "package app\nfunc registeredFeatures() []registeredFeature { return nil }", "lacks an implemented handler"},
		{"internal/app/other.go", "package app\nfunc helper() { _ = bindFeature(sample.Feature(), nil) }", "outside the list"},
		{"internal/app/other.go", "package app\nfunc helper() { list := registeredFeatures; _ = list }", "outside the list"},
		{"internal/app/other.go", "package app\nimport f \"xggit/internal/feature/sample\"\nvar _ = f.Feature", "reviewed by its own name"},
		{"internal/feature/sample/sample.go", declare("prepare)}", "func() {})}"), "not declared in one place"},
		{"internal/feature/sample/sample.go", declare(`ID: "sample.open"`, `ID: name`), "no literal identity"},
		{"internal/feature/sample/sample.go", declare("Availability: rules, ", ""), "lacks availability/state"},
		{"internal/feature/sample/sample.go", declare("Admission: feature.AdmitResolved, ", ""), "lacks target/undo"},
		{"internal/feature/sample/more.go", "package sample\nvar make = feature.NewCommand[Host, Args]", "not declared in one place"},
		{"internal/feature/sample/more.go", "package sample\nvar hidden = feature.Definition{ID: \"sample.hidden\"}", "not declared in one place"},
		{"internal/feature/sample/more.go", "package sample\nfunc change() { var d feature.Definition; d.ID = \"sample.hidden\" }", "not declared in one place"},
		{"internal/feature/sample/more.go", "package sample\ntype definition = feature.Definition", "not declared in one place"},
		{"internal/feature/sample/more.go", "package sample\nimport . \"xggit/internal/feature\"", "reviewed by its own name"},
		{"internal/feature/more.go", "package feature\nfunc Wrap(d Definition) Command[Host] { return NewCommand(d, prepare) }", "outside its feature"},
		{"internal/feature/more.go", "package feature\nvar hidden = Command[Host]{}", "outside its feature"},
		{"internal/app/other.go", "package app\nvar hidden = registeredFeature{}", "outside the list"},
		{"internal/app/other.go", "package app\nfunc change(c *featureCommand) { c.Title = \"\" }", "outside the list"},
		{"internal/app/features.go", strings.Replace(sampleList, "return []", "v := []", 1), "outside the list"},
		{"internal/app/features.go", strings.Replace(sampleList, "return []registeredFeature{", "return []registeredFeature{change(), ", 1), "outside the list"},
		{"internal/feature/sample/more.go", "package sample\nfunc hide() { feature.PanelFact = other }", "replaced or hidden"},
	} {
		if _, issues := scanFeature(t, map[string]string{tc.file: tc.source}); !strings.Contains(issues, tc.want) {
			t.Error(tc.file, tc.source, issues)
		}
	}
}
