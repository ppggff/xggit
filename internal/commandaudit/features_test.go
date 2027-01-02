package commandaudit

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const sampleFeature = `package sample
import ("xggit/internal/cmdexec"; "xggit/internal/feature")
const StateID feature.StateID = "sample"
const rules feature.AvailabilityID = "sample-open"
func prepare(h Host, args Args) (feature.Intent[Host], error) {return h.Open(args)}
func Feature() feature.Feature[Host] { return feature.Feature[Host]{Commands: []feature.Command[Host]{feature.NewCommand(feature.Definition{ID: "sample.open", Title: "Open", Admission: feature.AdmitResolved, Availability: rules, State: StateID, Result: feature.ResultAuxiliary}, prepare)}} }
`

const sampleSupport = `package feature
const AdmitResolved Admission = "resolved-target"
const ResultAuxiliary ResultID = "auxiliary"
const UndoFavorite Undo = "favorite"
const AdmitForeground Admission = "foreground"
const StateObservation StateID = "observation"
const ResultObservation ResultID = "observation"
`

const sampleQuery = `package sample
import ("xggit/internal/feature"; "xggit/internal/cmdkernel")
const rules feature.AvailabilityID = "observation"
func answer(h Host, args Args) (any,*cmdkernel.Error){return h.Snapshot(), nil}
func Feature() feature.Feature[Host] {return feature.Feature[Host]{Commands: []feature.Command[Host]{feature.NewQuery(feature.Definition{ID:"demo.new", Title:"Query state", Admission:feature.AdmitForeground, Availability:rules},answer)}}}
`

const sampleList = `package app
import ("xggit/internal/feature"; "xggit/internal/feature/sample")
func registeredFeatures() []registeredFeature { return []registeredFeature{bindFeature(sample.Feature(), func(a *App) sample.Host { return nil })} }
`

func scanFeature(t *testing.T, files map[string]string) (Report, string) {
	t.Helper()
	root := t.TempDir()
	for file, source := range map[string]string{
		"internal/structure/files.txt":      "features.go app registry\n",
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
	back := strings.Replace(sampleFeature, "Result: feature.ResultAuxiliary", "Result: feature.ResultAuxiliary, Undo: feature.UndoFavorite", 1)
	if r, issues := scanFeature(t, map[string]string{"internal/feature/sample/sample.go": back}); issues != "" || r.Commands[0].Undo != "favorite" {
		t.Fatal(issues, r.Commands)
	}
	reviewedFeature := false
	for _, f := range r.Functions {
		reviewedFeature = reviewedFeature || f.Key == "internal/feature/sample/sample.go:Feature" && f.Boundary == "execution"
	}
	if !reviewedFeature {
		t.Fatal("feature commands escape function review")
	}
}

func TestEveryFunctionOfAFeatureIsInventoried(t *testing.T) {
	r, _ := scanFeature(t, map[string]string{"internal/feature/sample/state.go": "package sample\nfunc (s State) WithOpen(v bool) State { s.open = v; return s }"})
	for _, f := range r.Functions {
		if f.Key == "internal/feature/sample/state.go:State.WithOpen" && f.Boundary == "execution" {
			return
		}
	}
	t.Fatal("a file without commands escapes the inventory", r.Functions)
}

func TestCommandLiteralsBelongToTheMethodThatUsesThem(t *testing.T) {
	const file = "internal/feature/sample/actions.go"
	r, issues := scanFeature(t, map[string]string{file: `package sample
type Button struct{}
type Row struct{}
func (Button) Action() string {return "sample.open"}
func (*Row) Action() string {return "unregistered"}`})
	if issues != "" {
		t.Fatal(issues)
	}
	want := map[string][]string{file + ":Button.Action": {"sample.open"}, file + ":*Row.Action": nil}
	for _, f := range r.Functions {
		if commands, ok := want[f.Key]; ok {
			if !slices.Equal(f.Commands, commands) {
				t.Errorf("%s used %q, want %q", f.Key, f.Commands, commands)
			}
			delete(want, f.Key)
		}
	}
	if len(want) != 0 {
		t.Fatal("missing methods", want)
	}
}

func TestFeatureCommandsCannotBypassTheListOrTheDeclaration(t *testing.T) {
	declare := func(old, new string) string { return strings.Replace(sampleFeature, old, new, 1) }
	for _, tc := range []struct{ file, source, want string }{
		{"internal/app/features.go", "package app\nfunc registeredFeatures() []registeredFeature { return nil }", "lacks an implemented handler"},
		{"internal/app/other.go", "package app\nfunc helper() { _ = bindFeature(sample.Feature(), nil) }", "outside the list"},
		{"internal/app/features.go", strings.Replace(sampleList, "sample.Feature()", "sample.Other()", 1), "outside the list"},
		{"internal/app/features.go", strings.Replace(sampleList, "func(a *App) sample.Host { return nil }", "nil", 1), "outside the list"},
		{"internal/app/features.go", strings.Replace(sampleList, "return nil", "_ = bindFeature(sample.Feature(), other); return nil", 1), "outside the list"},
		{"internal/feature/sample/sample.go", declare("func Feature()", "func Pages()"), "lacks an implemented handler"},
		{"internal/app/features.go", strings.Replace(sampleList, "sample.Feature()", "sample.Pages()", 1), "outside the list"},
		{"internal/app/features.go", strings.Replace(sampleList, "internal/feature/sample", "internal/other/sample", 1), "outside the list"},
		{"internal/app/features.go", strings.Replace(sampleList, "return []registeredFeature{", "return []registeredFeature{bindFeature(sample.Feature(), other), ", 1), "feature registered twice"},
		{"internal/app/other.go", "package app\nimport \"xggit/internal/feature/sample\"\nvar extra=sample.Feature", "outside the list"},
		{"internal/app/other.go", "package app\nfunc outside(){def(\"sample.new\", \"unbound\")}", "registered route"},
		{"internal/app/other.go", "package app\nfunc extra() commandDefinition { return commandDefinition{UICommandSpec:UICommandSpec{ID:\"sample.new\"}} }", "registered route"},
		{"internal/app/command_routes.go", "package app\nfunc buildFormalCommandRoutes(){}", "registered route"},
		{"internal/app/command_routes.go", "package app\nfunc extra(){_=typedCommandRoute}", "registered route"},
		{"internal/app/command_routes.go", "package app\nfunc extra(){_=route{query:func(){}}}", "registered route"},
		{"internal/app/other.go", "package app\nfunc helper() { list := registeredFeatures; _ = list }", "outside the list"},
		{"internal/app/command_availability.go", "package app\nfunc buildCommandAvailabilityProfiles(){_ = registeredFeatures()}", "outside the list"},
		{"internal/app/command_registry.go", "package app\nfunc commandDefinitionAt(){_ = registeredFeatures()}", "outside the list"},
		{"internal/app/command_registry.go", "package app\nfunc init(){ _ = registeredFeatures(); _ = registeredFeatures() }", "outside the list"},
		{"internal/app/ui_commands.go", "package app\nfunc buildCommandDefinitions(features []registeredFeature){var second []registeredFeature; _=second}", "outside the list"},
		{"internal/app/command_availability.go", "package app\nfunc other(features []registeredFeature){}", "outside the list"},
		{"internal/app/other.go", "package app\nimport f \"xggit/internal/feature/sample\"\nvar _ = f.Feature", "reviewed by its own name"},
		{"internal/feature/sample/sample.go", declare("prepare)}", "func() {})}"), "not declared in one place"},
		{"internal/feature/sample/sample.go", declare(`ID: "sample.open"`, `ID: name`), "no literal identity"},
		{"internal/feature/sample/sample.go", declare("Availability: rules, ", ""), "lacks availability/state"},
		{"internal/feature/sample/sample.go", declare("Admission: feature.AdmitResolved, ", ""), "lacks target/undo"},
		{"internal/feature/sample/sample.go", declare("State: StateID", "State: StateID, Undo: other"), "lacks target/undo"},
		{"internal/feature/sample/more.go", "package sample\nvar make = feature.NewCommand[Host, Args]", "not declared in one place"},
		{"internal/feature/sample/sample.go", declare("State: StateID", "State: feature.StateObservation"), "says it only observes"},
		{"internal/feature/sample/more.go", "package sample\nvar ask = feature.NewQuery[Host, Args]", "not declared in one place"},
		{"internal/feature/sample/more.go", "package sample\nvar ask = feature.NewQuery(feature.Definition{ID: \"sample.ask\", Title: \"Ask\", State: StateID}, answer)", "a state or result of its own"},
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

// Every function that a feature leaves in the application is reviewed, also one
// that no rule recognizes.
func TestApplicationSideOfAFeatureIsReviewed(t *testing.T) {
	const helper = "package app\nfunc plain() int { return 1 }\n"
	r, _ := scanFeature(t, map[string]string{
		"internal/structure/files.txt": "# list\nsample_host.go sample mount\nsample_pages.go sample coordination\nsample_old.go sample split\nother.go other mount\n",
		"internal/app/sample_host.go":  helper,
		"internal/app/sample_pages.go": helper,
		"internal/app/sample_old.go":   helper,
		"internal/app/other.go":        helper,
	})
	var got []string
	for _, f := range r.Functions {
		if strings.HasSuffix(f.Key, ":plain") && f.Boundary != "" {
			got = append(got, f.Key)
		}
	}
	if want := []string{"internal/app/sample_host.go:plain", "internal/app/sample_old.go:plain", "internal/app/sample_pages.go:plain"}; !slices.Equal(got, want) {
		t.Fatal(got)
	}
	root, err := FindRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	files, err := featureSideFiles(root)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"features.go": true, "page_kinds.go": true, "tag_pages.go": true, "discussion_commands.go": true, "page_state.go": false} {
		if files["internal/app/"+name] != want {
			t.Errorf("%s: expected feature review = %t", name, want)
		}
	}
}

// A rule that names a file which is gone reviews nothing.
func TestReviewScopeNamesExistingFiles(t *testing.T) {
	root, err := FindRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("audit.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range regexp.MustCompile(`"internal/app/[a-z0-9_]+\.go"`).FindAllString(string(raw), -1) {
		if _, err := os.Stat(filepath.Join(root, strings.Trim(name, `"`))); err != nil {
			t.Error(err)
		}
	}
}

// A reviewed name that no function has any more hides that its successor is
// not reviewed.
func TestReviewScopeNamesExistingFunctions(t *testing.T) {
	r, err := repositoryReport()
	if err != nil {
		t.Fatal(err)
	}
	declared := map[string]bool{}
	for _, f := range r.Functions {
		_, name, _ := strings.Cut(f.Key, ":")
		// Moved functions must match the exact destination. A same-named
		// method on another component must not silently satisfy the review.
		declared[f.Key] = true
		declared[name] = true
		if _, method, ok := strings.Cut(name, "."); ok {
			declared[method] = true
		}
	}
	for name := range executionAnchors {
		if !declared[name] {
			t.Error(name)
		}
	}
	// A consumer decides which command an interaction becomes.
	for _, f := range r.Functions {
		if strings.HasPrefix(f.Key, "internal/app/") && strings.HasPrefix(f.Key[strings.LastIndexAny(f.Key, ":.")+1:], "consume") && !f.NeedsReview() {
			t.Error("consumer without a review", f.Key)
		}
	}
	for key := range reviewedFunctions {
		if !slices.ContainsFunc(r.Functions, func(f Function) bool { return f.Key == key }) {
			t.Error(key)
		}
	}
}

func TestFeatureContractNamesNeverUseTheHostAsFallback(t *testing.T) {
	const local = `const rules feature.AvailabilityID = "sample-open"`
	const host = `package app
 const rules feature.AvailabilityID="host-only"`
	for _, decl := range []string{"", "const rules feature.AvailabilityID = elsewhere", "var rules feature.AvailabilityID = \"sample-open\""} {
		_, issues := scanFeature(t, map[string]string{
			"internal/feature/sample/sample.go": strings.Replace(sampleFeature, local, decl, 1),
			"internal/app/host_rules.go":        host,
		})
		if !strings.Contains(issues, "lacks availability/state") {
			t.Error(decl, issues)
		}
	}
	meta := map[string]string{"rules": "host-only", "sample.local": sameAs + "sample.rules", "sample.rules": "real", "feature.Rule": "shared"}
	for name, want := range map[string]string{"local": "real", "rules": "real", "feature.Rule": "shared", "unknown": ""} {
		if got := declaredValue(meta, "internal/feature/sample/commands.go", name); got != want {
			t.Error(name, got, want)
		}
	}
}
