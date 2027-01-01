package commandaudit

import (
	"flag"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// movedSources makes writeSource put the samples into another directory.
const movedSources = "XGGIT_AUDIT_SAMPLE_DIR"

// The parent runs every test. These checks read the repository or build
// packages at explicit paths, so neither relocation would change their input.
// samplePath fails if a listed test ever starts using a movable fixture.
var fixedLocationRules = []string{
	"TestMarkdownCompilerRejectsMutableProjectionAndBusinessAPIArguments",
	"TestRepositoryCommandBoundariesReviewed",
	"TestReviewScopeNamesExistingFunctions",
	"TestSettingsOfAFeatureAreWrittenBeforeTheyAreInstalled",
	"TestTheSettingsOfARepositoryAreSavedOnlyForTheirFeature",
	"TestUndoStateHasOnlyItsPublishers",
	"TestFeatureStateIsPlainData",
	"TestPageKindsStayInTheirTables",
	"TestValueRulesKeepToValues",
	"TestValueRulesAreReviewed",
	"TestKernelKeepsReviewedNamesAndPlainValues",
	"TestTypedEventPayloadsKeepTheirOriginalOwner",
	"TestEventArgumentsOfFeaturesCannotNamePages",
	"TestServicesCannotImportOwnedPackages",
	"TestReadingOperationBelongsToItsPreparation",
	"TestPageTargetsFollowCallsAcrossPackages",
	"TestRulesCoverEveryOwnedDirectory",
}

// A normal run discovers the rules that actually use a movable source.
// Record the whole top-level test so all its variants travel together.
type sampleUsers struct {
	sync.Mutex
	names  map[string]bool
	frozen bool
}

var movableRules = sampleUsers{names: make(map[string]bool)}

func (s *sampleUsers) record(t *testing.T) {
	t.Helper()
	name, _, _ := strings.Cut(t.Name(), "/")
	s.Lock()
	defer s.Unlock()
	if s.frozen && !s.names[name] {
		t.Fatalf("%s first used a movable fixture after relocation started. Keep its top-level test sequential", name)
	}
	s.names[name] = true
}

func (s *sampleUsers) filter(t *testing.T) string {
	t.Helper()
	// A filtered parent cannot discover the complete set. Repeat the
	// original conservative matrix, omitting only the guarded fixed paths.
	if flag.Lookup("test.run").Value.String() != "" || flag.Lookup("test.skip").Value.String() != "" {
		return "-test.skip=^(" + strings.Join(fixedLocationRules, "|") + ")$"
	}
	s.Lock()
	defer s.Unlock()
	s.frozen = true
	if len(s.names) == 0 {
		t.Fatal("no movable rules discovered")
	}
	names := slices.Sorted(maps.Keys(s.names))
	t.Logf("checking %d rules with movable sources", len(names))
	return "-test.run=^(" + strings.Join(names, "|") + ")$"
}

func TestRulesFollowMovedCode(t *testing.T) {
	if os.Getenv(movedSources) != "" {
		t.Skip("already running on moved samples")
	}
	// Resume only after all sequential top-level tests and their subtests.
	t.Parallel()
	filter := movableRules.filter(t)
	for _, dir := range []string{"internal/feature/sample", "internal/cmdkernel/sample"} {
		t.Run(dir, func(t *testing.T) {
			t.Parallel()
			cmd := exec.Command(os.Args[0], filter)
			// Include child counters in the parent's Go coverage profile.
			if dir := flag.Lookup("test.gocoverdir").Value.String(); dir != "" {
				cmd.Args = append(cmd.Args, "-test.gocoverdir="+dir)
			}
			cmd.Env = append(os.Environ(), movedSources+"="+dir)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
		})
	}
}

func violations(t *testing.T, files map[string]string) string {
	t.Helper()
	r := scanned(t, files)
	return strings.Join(Check(r, reviewed(r)), "\n")
}

func scanned(t *testing.T, files map[string]string) Report {
	t.Helper()
	root := t.TempDir()
	tabs, err := os.ReadFile("../workspacenav/tabs.go")
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(root, "go.mod"), "module xggit\n\ngo 1.27\n")
	writeFile(t, filepath.Join(root, "internal/workspacenav/tabs.go"), string(tabs))
	writeFile(t, filepath.Join(root, "internal/exampleui/action.go"), "package exampleui\ntype Action struct{ Value string }\ntype Report struct{ Actions []Action }")
	writeFile(t, filepath.Join(root, "internal/app/host.go"), `package app
import nav "xggit/internal/workspacenav"
type page struct{ body string }
type session struct{ pages nav.Tabs[*page] }
type App struct{ sessions nav.Tabs[*session] }
func (a *App) current() *session { return a.sessions.Current() }
`)
	for name, source := range files {
		writeFile(t, filepath.Join(root, name), source)
	}
	r, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// An event handler stays responsible for what it reaches in another package.
func TestPageTargetsFollowCallsAcrossPackages(t *testing.T) {
	kernel := `package cmdkernel
type Page struct{ Body string }
type session struct{ page *Page }
func (s *session) current() *Page { return s.page }
type Kernel struct{ s session }
func (k *Kernel) Pick() *Page { return k.s.current() }
func Pick(k *Kernel) *Page { return k.s.current() }
func Bound(p *Page) *Page { return p }
var PickVar = func(k *Kernel) *Page { return k.s.current() }
`
	for _, test := range []struct {
		call string
		want bool
	}{{"k.Pick()", true}, {"cmdkernel.Pick(k)", true}, {"held(k)", true}, {"cmdkernel.PickVar(k)", true}, {"again(k)", true}, {"cmdkernel.Bound(p)", false}} {
		issues := violations(t, map[string]string{
			"internal/cmdkernel/k.go": kernel,
			"internal/feature/sample/f.go": `package sample
import (
	"xggit/internal/cmdkernel"
	"xggit/internal/exampleui"
)
var held, again = cmdkernel.Pick, cmdkernel.PickVar
func dispatch(k *cmdkernel.Kernel, p *cmdkernel.Page, r exampleui.Report) { ` + test.call + `.Body = r.Actions[0].Value }`,
		})
		if got := strings.Contains(issues, "unbound page target: internal/cmdkernel/k.go"); got != test.want {
			t.Errorf("%s reported %v: %s", test.call, got, issues)
		}
	}
}

// Command arguments of a page event stay bound to the page in every package.
func TestEventRoutesCoverFeatures(t *testing.T) {
	for args, want := range map[string]bool{"[]byte(r.Actions[0].Value)": true, "cmdexec.EncodeArgs(r.Actions[0].Value)": false} {
		issues := violations(t, map[string]string{"internal/cmdexec/a.go": "package cmdexec\nfunc EncodeArgs(v any) []byte { return nil }\n", "internal/feature/sample/f.go": `package sample
import "xggit/internal/cmdexec"
import "xggit/internal/exampleui"
type App struct{}
var _ = cmdexec.EncodeArgs
func (a *App) invokeRawCommand(id string, args []byte) {}
func (a *App) dispatch(r exampleui.Report) { a.invokeRawCommand("file.select", ` + args + `) }`})
		if got := strings.Contains(issues, "event supplies command Arguments"); got != want {
			t.Errorf("%s reported %v: %s", args, got, issues)
		}
	}
}

// A feature may type the arguments of its controls, as long as none of them can
// name a page or a repository.
func TestEventArgumentsOfFeaturesCannotNamePages(t *testing.T) {
	for fields, want := range map[string]bool{
		"Path *string `json:\"path,omitempty\"`; Token string `json:\"token\"`": false,
		"Path string `json:\"page\"`":                                           true,
		"Repository string `json:\"where\"`":                                    true,
		"Path string":                                                           true,
		"More map[string]string `json:\"more\"`":                                true,
		"More struct{Page string} `json:\"more\"`":                              true,
		"Path string `json:\"path\"`}\nfunc (a Arguments) MarshalJSON() ([]byte, error) { return []byte(a.Path), nil }\ntype other struct {":  true,
		"Path string `json:\"path\"`}\nfunc (a *Arguments) MarshalText() ([]byte, error) { return []byte(a.Path), nil }\ntype other struct {": true,
	} {
		issues := violations(t, map[string]string{
			"internal/feature/sample/f.go": "package sample\ntype Arguments struct {" + fields + "}\n",
			"internal/app/f.go": `package app
import "encoding/json"
import "xggit/internal/exampleui"
import "xggit/internal/feature/sample"
func order(r exampleui.Report) sample.Arguments { return sample.Arguments{} }
func (a *App) invokeRawCommand(id string, args []byte) {}
func (a *App) dispatch(r exampleui.Report) { v := order(r); data, _ := json.Marshal(v); a.invokeRawCommand("file.select", data) }`})
		if got := strings.Contains(issues, "event supplies command Arguments"); got != want {
			t.Errorf("%s reported %v: %s", fields, got, issues)
		}
	}
}

func TestRulesCoverEveryOwnedDirectory(t *testing.T) {
	for _, dir := range []string{"internal/cmdkernel", "internal/cmdkernel/sub", "internal/cmdexec", "internal/feature", "internal/feature/f", "internal/feature/f/sub"} {
		if issues := violations(t, map[string]string{dir + "/x.go": "package x\ntype App struct{}\nfunc (a *App) loadFiles(int) {}\nfunc helper(a *App) { a.loadFiles(1) }\n"}); !strings.Contains(issues, "workspace result") {
			t.Errorf("%s is not checked: %s", dir, issues)
		}
	}
}

func TestServicesCannotImportOwnedPackages(t *testing.T) {
	for _, owned := range []string{"internal/cmdkernel", "internal/cmdexec", "internal/feature/f"} {
		for name, want := range map[string]string{
			"sessionstate": "snapshot storage imports application/UI authority",
			"updateexec":   "update execution package imports UI authority",
			"appexec":      "execution dependency reaches UI authority",
		} {
			issues := violations(t, map[string]string{
				owned + "/x.go":                "package x\n",
				"internal/" + name + "/bad.go": "package " + name + "\nimport _ \"xggit/" + owned + "\"\n",
			})
			if !strings.Contains(issues, want) {
				t.Errorf("%s may import %s: %s", name, owned, issues)
			}
		}
	}
}

func TestKernelKeepsReviewedNamesAndPlainValues(t *testing.T) {
	control := "package updatecontrol\ntype Fact struct{}\ntype Controller struct{}\n"
	for _, test := range []struct{ file, source, want string }{
		{"internal/cmdkernel/values.go", "package cmdkernel\nimport \"xggit/internal/gitread\"\ntype Execution struct{ Binding *gitread.Binding }\n", ""},
		{"internal/cmdkernel/values.go", "package cmdkernel\nimport \"xggit/internal/updatecontrol\"\ntype Target struct{ Update *updatecontrol.Fact }\n", "command kernel depends on another package"},
		{"internal/cmdexec/execution.go", "package cmdexec\nimport \"xggit/internal/cmdkernel\"\nvar _ cmdkernel.Policy\n", ""},
		{"internal/cmdexec/execution.go", "package cmdexec\nimport \"xggit/internal/updatecontrol\"\ntype Execution struct{ Update *updatecontrol.Fact }\n", "command execution depends on another package"},
		{"internal/cmdexec/arguments.go", "package cmdexec\nimport \"xggit/internal/commandschema\"\nvar _ commandschema.Spec\n", "command execution depends on another package"},
		{"internal/cmdexec/arguments.go", "package cmdexec\nimport \"xggit/internal/commandjson\"\nvar _=commandjson.Object\n", ""},
		{"internal/cmdkernel/values.go", "package cmdkernel\nimport \"xggit/internal/commandjson\"\nvar _=commandjson.Object\n", "command kernel depends on another package"},
		{"internal/app/other.go", "package app\nimport x \"xggit/internal/cmdexec\"\nvar _ x.Args\n", "package is reviewed by its own name"},
		{"internal/copy/run.go", "package cmdexec\ntype Args struct{}\n", "package takes the reviewed name cmdexec"},
		{"internal/app/other.go", "package app\nimport k \"xggit/internal/cmdkernel\"\nvar _ k.Policy\n", "package is reviewed by its own name"},
		{"internal/cmdkernel/facts.go", "package cmdkernel\ntype ResultContract struct{ Effects []string }\n", ""},
		{"internal/cmdkernel/facts.go", "package cmdkernel\ntype ResultContract struct{}\ntype ResultSpec struct{ Extra []ResultContract }\n", "unsafe result declaration"},
		{"internal/cmdkernel/facts.go", "package cmdkernel\ntype Related struct{}\ntype StateContract struct{ Rules []Related }\n", "nonlocal result authority"},
		{"internal/cmdkernel/facts.go", "package cmdkernel\ntype ResultContract struct{ Allow func(string) bool }\n", "leaks mutable or callable shape"},
		{"internal/cmdkernel/facts.go", "package cmdkernel\ntype ResultContract struct{ Extra Extra }\ntype Extra struct{ Allow func(string) bool }\n", "leaks mutable or callable shape"},
		{"internal/app/ui_command_types.go", "package app\ntype Execution struct{ OnTask func() }\n", "command observer authority escapes owner"},
		{"internal/feature/copy/policy.go", "package cmdkernel\nconst DiscardCanceledRead = 2\n", "package takes the reviewed name cmdkernel"},
		{"internal/copy/policy.go", "package cmdkernel\nconst DiscardCanceledRead = 2\n", "package takes the reviewed name cmdkernel"},
		{"internal/app/other.go", "package app\nimport cmdkernel \"xggit/internal/workspacenav\"\nvar _ cmdkernel.Tabs[int]\n", "import takes the reviewed name cmdkernel"},
	} {
		got := violations(t, map[string]string{
			"internal/commandschema/spec.go":    "package commandschema\ntype Spec struct{}\n",
			"internal/commandjson/object.go":    "package commandjson\nfunc Object() {}\n",
			"internal/updatecontrol/control.go": control,
			"internal/gitread/binding.go":       "package gitread\ntype Binding struct{}\n",
			"internal/cmdkernel/policy.go":      "package cmdkernel\ntype Policy int\n",
			"internal/cmdexec/arguments.go":     "package cmdexec\ntype Args struct{}\n",
			test.file:                           test.source,
		})
		found := strings.Contains(got, "registered route")
		if test.want == "" && found || !strings.Contains(got, test.want) {
			t.Errorf("%s got %s, want %q", test.source, got, test.want)
		}
	}
	// The shape rule looks for the contract by name.
	facts, err := os.ReadFile("../cmdkernel/facts.go")
	if err != nil || !strings.Contains(string(facts), "\ntype ResultContract struct {") {
		t.Error("the kernel no longer declares ResultContract", err)
	}
}

func TestASavedChangeIsInstalledByItsPublication(t *testing.T) {
	const good = `package favorites
func (v *change) Apply(h Host, e *cmdexec.Execution) error {
	install, err := h.Save(e, c)
	if err != nil { return err }
	return e.Kernel.CommitGuard(g, live, effects, func() cmdkernel.StateToken {
		install()
		return h.StateToken()
	})
}
`
	scanAs := func(file, source string) string {
		root := t.TempDir()
		writeSource(t, root, "app.go", "package app\n")
		writeFile(t, filepath.Join(root, file), source)
		r, err := Scan(root)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(r.Violations, "\n")
	}
	scan := func(source string) string { return scanAs("internal/feature/favorites/change.go", source) }
	const issue = "saved change installed outside its publication"
	if got := scan(good); strings.Contains(got, issue) {
		t.Fatal(got)
	}
	search := strings.NewReplacer("package favorites", "package search", "*change", "*manage", "h.Save(e, c)", "h.SavedSearches().Save(next)").Replace(good)
	const records = "internal/feature/search/manage.go"
	if got := scanAs(records, search); strings.Contains(got, issue) {
		t.Fatal(got)
	}
	for _, bad := range []string{
		strings.Replace(search, "h.SavedSearches().Save(next)", "h.Save(next)", 1),
		strings.Replace(search, "*manage", "*selecting", 1),
		strings.Replace(search, "Apply(", "Prepare(", 1),
		strings.Replace(search, "install()", "go install()", 1),
		strings.Replace(search, "install()", "", 1),
		strings.Replace(search, "CommitGuard", "OnReceipt", 1),
	} {
		if got := scanAs(records, bad); !strings.Contains(got, issue) {
			t.Error("record publication escape", bad)
		}
	}
	const place = "package search\ntype State struct{}\nfunc (s State) Save() int { return 1 }\nfunc (s State) move() int { return s.Save() }\n"
	if got := scanAs("internal/feature/search/state.go", place); strings.Contains(got, issue) {
		t.Fatal(got)
	}
	for _, source := range []string{strings.Replace(place, "s.Save()", "h.Save()", 1), strings.Replace(place, "(s State) move", "(s Host) move", 1)} {
		if got := scanAs("internal/feature/search/state.go", source); !strings.Contains(got, issue) {
			t.Error("saving elsewhere was accepted", source)
		}
	}
	if got := scanAs("internal/feature/search/manage.go", place); !strings.Contains(got, issue) {
		t.Error("saving a place among the records was accepted")
	}
	for name, change := range map[string][2]string{
		"before":  {"	return e.Kernel", "	install()\n	return e.Kernel"},
		"later":   {"		install()\n", "		go install()\n"},
		"never":   {"		install()\n", ""},
		"handed":  {"		install()\n", "		keep(install)\n"},
		"another": {"CommitGuard", "OnReceipt"},
		"renamed": {"install, err := h.Save(e, c)", "show, err := h.Save(e, c); install := show"},
		"dropped": {"install, err := h.Save(e, c)", "_, err := h.Save(e, c)"},
	} {
		if got := scan(strings.Replace(good, change[0], change[1], 1)); !strings.Contains(got, issue) {
			t.Error(name, "was accepted", got)
		}
	}
}

// Requests use the cmdexec payload marker even when they live outside the
// execution package. Neither aliases nor pointer methods grant a UI a route.
func TestTypedEventPayloadsKeepTheirOriginalOwner(t *testing.T) {
	const markers = `package cmdexec
type Empty struct{}
type Payload interface { commandPayload() }
func(Empty) commandPayload(){}
type Address struct { Repository string @json:"repository"@;Page string @json:"page"@ }
`
	for _, tc := range []struct{ decl, body, issue string }{
		{"type choice struct{cmdexec.Empty;Path string}", `_ = choice{Path:r.Actions[0].Value}`, ""},
		{"type choice struct{cmdexec.Empty;Page string @json:\"page\"@}", `_ = choice{Page:r.Actions[0].Value}`, "event supplies command Page"},
		{"type origin = cmdexec.Address;type choice struct{origin}", `var v choice;v.Repository=r.Actions[0].Value`, "event supplies command Repository"},
		{"type choice struct{cmdexec.Empty;Path string @json:\"page\"@}", `_ = choice{Path:r.Actions[0].Value}`, "aliases an owner field"},
		{"type choice struct{cmdexec.Empty};func(*choice) MarshalJSON()([]byte,error){return nil,nil}", "_ = choice{}", "overrides its encoding"},
		{"type odd struct{Page string};type choice struct{cmdexec.Empty;odd}", `_ = choice{}`, "embeds an unchecked type"},
		{"", `_ = struct{cmdexec.Empty; Alias string @json:"page"@}{Alias:r.Actions[0].Value}`, "aliases an owner field"},
		{"", `type choice struct{cmdexec.Empty;Owner string @json:"repository"@};_ = choice{Owner:r.Actions[0].Value}`, "aliases an owner field"},
		{"type choice = struct{cmdexec.Empty; Alias string @json:\"page\"@}", `_ = choice{Alias:r.Actions[0].Value}`, "aliases an owner field"},
		{"type choice struct{cmdexec.Payload;Path string}", `_ = choice{Path:r.Actions[0].Value}`, "embeds an unchecked type"},
	} {
		got := violations(t, map[string]string{
			"internal/cmdexec/target.go": strings.ReplaceAll(markers, "@", string(rune(96))),
			"internal/app/order.go":      "package app\nimport \"xggit/internal/cmdexec\"\nimport \"xggit/internal/exampleui\"\n" + strings.ReplaceAll(tc.decl, "@", string(rune(96))) + "\nfunc (a *App) dispatch(r exampleui.Report){" + strings.ReplaceAll(tc.body, "@", string(rune(96))) + "}",
		})
		if tc.issue != "" && !strings.Contains(got, tc.issue) || tc.issue == "" && strings.Contains(got, "unbound page target") {
			t.Error(tc, got)
		}
	}
}

// The former dispatch switch cannot be bypassed by installing an arbitrary
// function or calling a prepared operation from a widget or worker.
func TestReadingOperationBelongsToItsPreparation(t *testing.T) {
	const declarations = `package app
type readOperation func(*App, int) error
type readLifecycleIntent struct{operation readOperation}
func (a *App) applyPageRequest(e int)error{return nil}
func (a *App) applyCatalogWrite(e int)error{return nil}
`
	check := func(extra string) string {
		return violations(t, map[string]string{"internal/app/page_request.go": declarations + extra})
	}
	const reason = "unreviewed reading operation"
	if got := check(`func(a *App)preparePageRequest(){v:=&readLifecycleIntent{};v.operation=(*App).applyPageRequest}`); strings.Contains(got, reason) {
		t.Fatal(got)
	}
	for _, body := range []string{
		`func(a *App)preparePageRequest(){v:=&readLifecycleIntent{};v.operation=(*App).applyCatalogWrite}`,
		`func(a *App)act(){_=&readLifecycleIntent{operation:(*App).applyPageRequest}}`,
		`func(a *App)act(v *readLifecycleIntent){_=&v.operation}`,
		`func(a *App)act(v *readLifecycleIntent){run:=v.operation;run(a,0)}`,
		`func(a *App)act(v *readLifecycleIntent){v.operation(a,0)}`,
		`func(a *App)act(){_=&readLifecycleIntent{(*App).applyPageRequest}}`,
	} {
		if got := check(body); !strings.Contains(got, reason) {
			t.Error(body, got)
		}
	}
}
