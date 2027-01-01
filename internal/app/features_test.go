package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/about"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
	"xggit/internal/workspacesnapshot"
)

func TestAboutLinkAnswersForEveryStateOfItsWindow(t *testing.T) {
	const closed, changed, closing = "请先打开关于 xggit", "原关于面板已变化", "应用正在关闭"
	for _, tc := range []struct {
		name, args    string
		open, closing bool
		browser       error
		status, code  string
		message       string
		disabled      string
	}{
		{"no target", `{}`, true, false, nil, "rejected", "invalid_arguments", "缺少参数：target", ""},
		{"other target", `{"target":"other"}`, true, false, nil, "rejected", "invalid_arguments", "参数值无效：target", ""},
		{"extra argument", `{"target":"releases","extra":1}`, true, false, nil, "rejected", "invalid_arguments", "未知参数：extra", ""},
		{"closed", `{"target":"releases"}`, false, false, nil, "rejected", "invalid_target", changed, closed},
		{"other window", `{"target":"releases","projectionToken":"about:x:1"}`, true, false, nil, "rejected", "invalid_target", changed, ""},
		{"quitting", `{"target":"releases"}`, true, true, nil, "rejected", "invalid_target", closing, closing},
		{"quitting after closing", `{"target":"releases"}`, false, true, nil, "rejected", "invalid_target", closing, closing},
		{"no browser", `{"target":"releases"}`, true, false, errors.New("none"), "failed", "execution_failed", "无法打开浏览器: none", ""},
		{"opened", `{"target":"releases"}`, true, false, nil, "completed", "", "", ""},
	} {
		a := &App{closing: tc.closing}
		a.about.state = about.New("notes").WithOpen(tc.open, 7)
		opened := 0
		a.openExternal = func(string) error { opened++; return tc.browser }
		r := a.ExecuteUICommand(commandRequest("about.link", tc.args))
		var failure cmdkernel.Error
		if r.Error != nil {
			failure = *r.Error
		}
		d, _ := findCommand("about.link")
		if r.Status != tc.status || failure.Code != tc.code || failure.Message != tc.message || a.commandDisabled(d) != tc.disabled {
			t.Error(tc.name, r.Status, failure, a.commandDisabled(d))
		}
		if tried := tc.status != "rejected"; (opened == 1) != tried || (len(r.Receipts) == 1) != (tc.status == "completed") {
			t.Error(tc.name, "opened", opened, r.Receipts)
		} else if e := a.commands.Execution(r.RequestID); tried && !e.ApplicationControl {
			t.Error(tc.name, "closing the window would cancel other work")
		}
	}
}

type sampleHost struct {
	featureHost
	owner *session
	page  *page
}

type sampleIntent struct{}

func (sampleIntent) Start(sampleHost) (feature.Start, error) { return feature.Start{}, nil }
func (sampleIntent) Apply(_ sampleHost, e *cmdexec.Execution) error {
	return e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: "about.link.opened"}}, func() cmdkernel.StateToken { return cmdkernel.StateToken{} })
}

type sampleRequest struct {
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Path       string `json:"path,omitempty"`
}

// installSample registers a feature next to the real ones for one test.
func installSample(t *testing.T, f feature.Feature[sampleHost]) {
	t.Helper()
	routes, profiles, registry := maps.Clone(formalCommandRoutes), commandAvailabilityProfiles, builtinCommandRegistry
	t.Cleanup(func() {
		formalCommandRoutes, commandAvailabilityProfiles, builtinCommandRegistry = routes, profiles, registry
	})
	bound := bindFeature(f, func(target availabilityContext) sampleHost {
		return sampleHost{featureHost{target.App}, target.owner, target.page}
	})
	definitions := buildCommandDefinitions(registeredFeatures())
	for _, c := range bound.commands {
		formalCommandRoutes[feature.HandlerFor(c.ID)] = c.route
		definitions = append(definitions, c.command())
	}
	commandAvailabilityProfiles = buildCommandAvailabilityProfiles(append(registeredFeatures(), bound))
	builtinCommandRegistry = mustRegisterCommands(definitions)
}

// A rule and the preparation see the page and arguments that a command names,
// in a menu, in the command's form and in a run.
func TestFeatureRulesAndPreparationSeeTheNamedPage(t *testing.T) {
	a, first, _ := readingFixture(t)
	s := a.current()
	second := newPage(first.repo, "second", "history")
	s.pages.Append(second)
	s.pages.SelectAt(0)
	asked, prepared := "", ""
	catalogOwners := map[string]string{}
	see := func(h sampleHost) string {
		if h.page == nil {
			return "none"
		}
		return h.page.ID()
	}
	command := func(id string, admission feature.Admission, needs feature.Needs) feature.Command[sampleHost] {
		return feature.NewCommand(feature.Definition{ID: id, Title: id, Action: "sample", Outcomes: feature.Publishes("about.link.opened"), Needs: needs, Admission: admission, Availability: "sample", State: stateWorkspace, Result: feature.ResultExternal,
			Parameters: []feature.Parameter{{Name: "repository", Title: "r", Type: "string"}, {Name: "page", Title: "p", Type: "string", Required: needs == feature.NeedsPage}, {Name: "path", Title: "f", Type: "string"}},
		}, func(h sampleHost, args sampleRequest) (feature.Intent[sampleHost], error) {
			prepared = see(h) + " " + args.Path
			if args.Path == "refused" {
				return nil, fmt.Errorf("wrapped: %w", &feature.Rejection{Code: "sample_code", Message: "no"})
			}
			return sampleIntent{}, nil
		})
	}
	installSample(t, feature.Feature[sampleHost]{
		Name: "sample",
		Rules: []feature.Rule[sampleHost]{{ID: "sample", Unavailable: func(h sampleHost, q feature.Question) string {
			if q.Arguments == nil {
				catalogOwners[q.Command] = see(h)
				return "" // The command list, which every run also observes.
			}
			args, err := feature.Decode[sampleRequest](q.Arguments)
			if err != nil {
				t.Error(err)
			}
			asked = see(h) + " " + q.Command + " " + args.Path
			if args.Path == "blocked" {
				return "blocked"
			}
			return ""
		}}},
		Commands: []feature.Command[sampleHost]{
			command("sample.page", feature.AdmitResolved, feature.NeedsPage),
			command("sample.front", feature.AdmitForeground, feature.NeedsNothing),
			command("sample.repository", feature.AdmitExplicitOwner, feature.NeedsRepository),
		},
	})
	// A single observation shares its foreground across all three rules.
	// The next observation must resolve it again, even after a round trip.
	for _, active := range []*page{first, second, first} {
		s.pages.Select(active)
		clear(catalogOwners)
		list := a.commandObservationSpecs()
		for _, id := range []string{"sample.page", "sample.front", "sample.repository"} {
			if _, disabled, ok := list.Find(id); !ok || disabled != "" || catalogOwners[id] != active.ID() {
				t.Fatalf("catalog %s: owner %q, want %q, disabled %q, found %t", id, catalogOwners[id], active.ID(), disabled, ok)
			}
		}
	}
	repository := s.repo.Identity()
	form := func(id string, values map[string]string) string {
		asked = ""
		a.commandPanel.State = a.commandPanel.WithForm(a.commandPanel.ID(), values)
		d, _ := findCommand(id)
		return a.commandFormDisabled(d.UICommandSpec)
	}
	if got := form("sample.page", map[string]string{"page": second.ID(), "path": "file"}); got != "" || asked != second.ID()+" sample.page file" {
		t.Error("the form asked about", asked, got)
	}
	if got := form("sample.page", map[string]string{"page": second.ID(), "path": "blocked"}); got != "blocked" {
		t.Error("the form offers a blocked command", got)
	}
	if got := form("sample.repository", map[string]string{"repository": repository, "path": "file"}); got != "" || asked != first.ID()+" sample.repository file" {
		t.Error("the form asked about", asked, got)
	}
	if got := form("sample.repository", map[string]string{"repository": "gone"}); got == "" || asked != "" {
		t.Error("the form asked about a closed repository", asked, got)
	}
	if form("sample.front", map[string]string{"path": "file"}); asked != first.ID()+" sample.front file" {
		t.Error("the form asked about", asked)
	}
	run := func(id, arguments string) (cmdexec.Result, string) {
		asked, prepared = "", ""
		r := a.ExecuteUICommand(commandRequest(id, arguments))
		code := ""
		if r.Error != nil {
			code = r.Error.Code
		}
		return r, code
	}
	for _, tc := range []struct{ id, arguments, code, asked, prepared string }{
		{"sample.front", `{"path":"file"}`, "", first.ID() + " sample.front file", first.ID() + " file"},
		{"sample.front", `{"path":"blocked"}`, "unavailable", first.ID() + " sample.front blocked", ""},
		{"sample.front", `{"path":"refused"}`, "sample_code", first.ID() + " sample.front refused", first.ID() + " refused"},
		{"sample.page", `{}`, "invalid_arguments", "", ""},
		{"sample.page", `{"page":"gone"}`, "invalid_target", "", ""},
		{"sample.page", fmt.Sprintf(`{"page":%q,"path":"file"}`, second.ID()), "", "", second.ID() + " file"},
		{"sample.repository", `{"path":"file"}`, "", first.ID() + " sample.repository file", first.ID() + " file"},
		{"sample.repository", `{"repository":"gone"}`, "invalid_target", "", ""},
		{"sample.repository", fmt.Sprintf(`{"repository":%q}`, repository), "", "", first.ID() + " "},
	} {
		if r, code := run(tc.id, tc.arguments); code != tc.code || asked != tc.asked || prepared != tc.prepared || (code == "") != (r.Status == "completed") {
			t.Errorf("%s %s: %s %q asked %q prepared %q %v", tc.id, tc.arguments, r.Status, code, asked, prepared, r.Error)
		}
	}
	run("sample.front", `{"path":"file"}`)
	run("sample.repository", `{"path":"file"}`)
	recorded := map[string]string{}
	for _, v := range a.operationStore().Snapshot() {
		if v.Command != nil {
			recorded[v.Command.ID] = v.RepositoryPath
		}
	}
	if path, ok := recorded["sample.front"]; !ok || path != "" || recorded["sample.repository"] != s.repo.Location() {
		t.Error("recorded for", recorded)
	}
	// A repository without pages can still be named, and nothing asks a rule
	// for a page or repository that is not there.
	s.pages = workspacenav.Tabs[*page]{}
	if _, code := run("sample.repository", fmt.Sprintf(`{"repository":%q}`, repository)); code != "" || prepared != "none " {
		t.Error("a repository without pages", code, prepared)
	}
	page, _ := findCommand("sample.page")
	named := commandInput{DomainRaw: json.RawMessage(`{}`)}
	if asked = ""; a.commandDisabledWith(page, named) == "" || asked != "" {
		t.Error("asked without a page", asked)
	}
	repo, _ := findCommand("sample.repository")
	if asked = ""; (&App{}).commandDisabledWith(repo, named) == "" || asked != "" {
		t.Error("asked without a repository", asked)
	}
}

func TestFeatureRuleNeedsACondition(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("accepted a rule that would fail when it is asked")
		}
	}()
	bindFeature(feature.Feature[sampleHost]{Rules: []feature.Rule[sampleHost]{{ID: "sample"}}}, func(availabilityContext) sampleHost { return sampleHost{} })
}

// Arguments that a run passes to the application's own rules change nothing:
// the rules that read them belong to commands that always name their page.
func TestRulesReadingArgumentsBelongToCommandsThatNameTheirPage(t *testing.T) {
	for _, d := range commandDefinitions() {
		switch d.contract.availability {
		case "page-creation", "page-close", "history-load":
			if d.admission == feature.AdmitForeground || d.admission == feature.AdmitExplicitOwner && !commandNeedsPage(d, commandInput{}) {
				t.Error("asked about the foreground with arguments:", d.ID)
			}
		}
	}
}

func TestFeatureCommandLeavesUndoAloneAndStartsNoTask(t *testing.T) {
	a, _, _ := readingFixture(t)
	k, err := cmdkernel.New(t.Context(), cmdkernel.Start{ExecutionID: "run", CommandID: "about.link"})
	if err != nil {
		t.Fatal(err)
	}
	e := cmdexec.New(cmdexec.Result{RequestID: "run", CommandID: "about.link"}, k, &sampleIntent{})
	a.current().undoRun.cancel = func() { t.Error("canceled an undo") }
	a.commands.active = e
	a.prepareCommandSteering(e, "", nil)
	a.commands.active, a.current().undoRun.cancel = nil, nil
	if a.taskOwnerAllowed(e, nil) || k.Result.Error == nil || k.Result.Error.Code != "missing_task_contract" {
		t.Fatal("admitted a task that nothing guards", k.Result)
	}
}

func TestEveryFeatureCommandIsListedOnce(t *testing.T) {
	names := map[string]bool{}
	listed := map[string]bool{}
	for _, f := range registeredFeatures() {
		if f.name == "" || names[f.name] {
			t.Fatal("missing or repeated feature", f.name)
		}
		names[f.name] = true
		if len(f.commands) == 0 && len(f.states) == 0 && len(f.parts) == 0 {
			t.Errorf("%s declares neither commands nor observation or checkpoint state", f.name)
		}
		for _, contract := range f.states {
			if contract.ID == "" || len(contract.Fields) == 0 || len(contract.Owners) == 0 || contract.Default == "" || contract.Restore == "" || contract.Save == "" || contract.SaveFailure == "" {
				t.Errorf("incomplete state declaration for %s", f.name)
			}
			for _, field := range contract.Fields {
				if !feature.StateFieldExists(reflect.TypeFor[UIStateSnapshot](), strings.Split(field, ".")) {
					t.Errorf("unknown state field for %s: %s", f.name, field)
				}
			}
		}
		for _, c := range f.commands {
			d, ok := findCommand(c.ID)
			if !ok || d.handler != feature.HandlerFor(c.ID) {
				t.Fatal("the command list leaves out", c.ID)
			}
			listed[string(d.handler)] = true
		}
	}
	// A feature without commands must also declare how its observations
	// survive a page change or restart.
	entries, err := os.ReadDir("../feature")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if !entry.IsDir() || entry.Name() == "testdata" {
			continue
		}
		if !names[entry.Name()] {
			t.Errorf("missing feature registration for %s", entry.Name())
		}
		delete(names, entry.Name())
	}
	for extra := range names {
		t.Errorf("registration without a feature package: %s", extra)
	}
	for _, d := range commandDefinitions() {
		if strings.HasPrefix(string(d.handler), "feature:") && !listed[string(d.handler)] {
			t.Fatal("no feature provides", d.ID)
		}
	}
}

// Each field of a saved record has one owner, and the feature's own form keeps
// the field's name and JSON shape.
func TestFeaturePartsOwnFieldsOfTheWorkspaceFile(t *testing.T) {
	records := map[string]any{"AppPageSidebar": workspacesnapshot.AppPageSidebar{}, "AppPageInputs": workspacesnapshot.AppPageInputs{}, "AppPageReading": workspacesnapshot.AppPageReading{}, "AppSavedPage": workspacesnapshot.AppSavedPage{}, "AppSavedPanels": workspacesnapshot.AppSavedPanels{}, "AppSavedVersionFiles": workspacesnapshot.AppSavedVersionFiles{}}
	owner := map[string]string{}
	for _, f := range registeredFeatures() {
		for _, p := range f.parts {
			record, ok := records[p.Record]
			if !ok {
				t.Fatal("unknown workspace record", f.name, p.Record)
			}
			for _, field := range reflect.VisibleFields(p.Saved()) {
				key := p.Record + "." + field.Name
				if owner[key] != "" {
					t.Fatal("two owners", key, owner[key], f.name)
				}
				owner[key] = f.name
				kept, ok := reflect.TypeOf(record).FieldByName(field.Name)
				if !ok || kept.Tag.Get("json") != field.Tag.Get("json") {
					t.Fatal("the workspace file has no such field", key)
				}
				filled := reflect.New(p.Saved()).Elem()
				fillSample(filled.FieldByIndex(field.Index), cmp.Or(savedChoices[field.Name], "sample"))
				raw, err := json.Marshal(filled.Interface())
				if err != nil {
					t.Fatal(err)
				}
				again, err := p.Reload(raw)
				restored := reflect.New(p.Saved())
				if err == nil {
					err = json.Unmarshal(again, restored.Interface())
				}
				if err != nil || marshalText(t, restored.Elem().FieldByIndex(field.Index)) != marshalText(t, filled.FieldByIndex(field.Index)) {
					t.Fatalf("%s is lost on restore: %s %s %v", key, raw, again, err)
				}
				whole := reflect.New(reflect.TypeOf(record))
				if err := json.Unmarshal(raw, whole.Interface()); err != nil {
					t.Fatal(err)
				}
				if a, b := filled.FieldByIndex(field.Index), whole.Elem().FieldByIndex(kept.Index); !sameJSON(t, a, b) {
					t.Fatal("the workspace file writes the field differently", key, marshalText(t, a), marshalText(t, b))
				}
			}
		}
	}
}

// sameJSON ignores the order in which a record writes its fields.
func sameJSON(t *testing.T, a, b reflect.Value) bool {
	t.Helper()
	var x, y any
	if err := errors.Join(json.Unmarshal([]byte(marshalText(t, a)), &x), json.Unmarshal([]byte(marshalText(t, b)), &y)); err != nil {
		t.Fatal(err)
	}
	return reflect.DeepEqual(x, y)
}

func marshalText(t *testing.T, v reflect.Value) string {
	t.Helper()
	raw, err := json.Marshal(v.Interface())
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// savedChoices are values of the fields, or keys of the maps, that keep only
// what their feature knows.
var savedChoices = map[string]string{
	"Level": "WARN", "Section": "stdin", "Reading": "stdout",
	"DiagnosticFilter": "仅异常", "DiagnosticSource": "上次运行", "DiagnosticKind": "Git 调用",
	"ActionResult": "仅异常", "Kind": "blame", "FileSort": "name",
}

func fillSample(v reflect.Value, text string) {
	// Git commits encode private provenance and compact identity through a
	// custom codec. Exercise its wire fields without mutating private memory.
	if v.Type() == reflect.TypeFor[gitread.Commit]() {
		c := gitread.Commit{SummaryOnly: true, Shallow: true, OID: "sample", Parents: []string{"parent"}, Author: "author", Message: text, Time: 7}
		v.Set(reflect.ValueOf(c.WithIdentity(gitread.CommitIdentity{Email: "a@example.test", Committer: "C", CommitterEmail: "c@example.test", CommitTime: 8})))
		return
	}

	switch v.Kind() {
	case reflect.String:
		v.SetString(text)
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int, reflect.Int64:
		v.SetInt(7)
	case reflect.Uint64:
		v.SetUint(7)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(7)
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fillSample(v.Elem(), "sample")
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fillSample(v.Index(0), "sample")
	case reflect.Map:
		key, value := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		fillSample(key, text)
		fillSample(value, "sample")
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(key, value)
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type() == reflect.TypeFor[workspacesnapshot.AppFilesModeReading]() && v.Type().Field(i).Name == "Mode" {
				v.Field(i).SetInt(1) // the other file list can only be changes (0) or tree (1)
				continue
			}
			fillSample(v.Field(i), cmp.Or(savedChoices[v.Type().Field(i).Name], "sample"))
		}
	}
}

// workIntent does its work in the background and publishes effect.
type workIntent struct{ effect string }

func (workIntent) Start(sampleHost) (feature.Start, error) { return feature.Start{}, nil }
func (workIntent) TaskGuard(uint64) cmdkernel.Guard        { return cmdkernel.Guard{} }
func (v workIntent) Apply(h sampleHost, e *cmdexec.Execution) error {
	h.Worker(e, h.a.updates.RevealTask())(feature.Work{Name: "sample", Do: func(context.Context) (func(feature.Answer), error) {
		return func(answer feature.Answer) {
			answer.Commit([]cmdkernel.Effect{{Kind: v.effect}}, func() {})
		}, nil
	}})
	return nil
}

func TestFeatureWorkThatCannotPublishFailsItsCommand(t *testing.T) {
	for effect, want := range map[string]string{"about.link.opened": "completed", "": "failed"} {
		a, _, _ := readingFixture(t)
		installSample(t, feature.Feature[sampleHost]{Name: "sample",
			Rules: []feature.Rule[sampleHost]{{ID: "sample", Unavailable: func(sampleHost, feature.Question) string { return "" }}},
			Commands: []feature.Command[sampleHost]{feature.NewCommand(feature.Definition{ID: "sample.work", Title: "work", Outcomes: feature.Publishes("about.link.opened").Reads(), Action: "sample", Admission: feature.AdmitForeground, Availability: "sample", State: stateWorkspace, Result: feature.ResultExternal},
				func(sampleHost, sampleRequest) (feature.Intent[sampleHost], error) { return workIntent{effect}, nil })},
		})
		q := fileSelectionQueue(a)
		r := a.ExecuteUICommand(commandRequest("sample.work", `{}`))
		if r.Status != "accepted" {
			t.Fatal(r)
		}
		fileSelectionApply(t, q)
		if got, _ := a.UICommandResult(r.RequestID); got.Status != want || (got.Error == nil) != (want == "completed") {
			t.Error(effect, got.Status, got.Error)
		}
	}
}
