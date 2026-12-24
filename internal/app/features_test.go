package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/about"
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
		} else if e := a.commands.executions[r.RequestID]; tried && !e.ApplicationControl {
			t.Error(tc.name, "closing the window would cancel other work")
		}
	}
}

type sampleHost struct {
	featureHost
	page string
}

type sampleIntent struct{}

func (sampleIntent) Target() cmdkernel.Target                   { return cmdkernel.Target{} }
func (sampleIntent) Apply(sampleHost, *cmdexec.Execution) error { return nil }

func TestFeatureRulesAndPreparationSeeTheNamedPage(t *testing.T) {
	a, first, _ := readingFixture(t)
	second := newPage(first.repo, "second", "history")
	a.current().pages.Append(second)
	a.current().pages.SelectAt(0)
	type request struct {
		Page string `json:"page,omitempty"`
	}
	var prepared, asked string
	bound := bindFeature(feature.Feature[sampleHost]{
		Name: "sample",
		Rules: []feature.Rule[sampleHost]{{ID: "sample", Unavailable: func(h sampleHost, q feature.Question) string {
			asked = h.page + " " + q.Command + " " + q.Arguments.Path
			return ""
		}}},
		Commands: []feature.Command[sampleHost]{feature.NewCommand(feature.Definition{ID: "sample.run", Result: feature.ResultAuxiliary}, func(h sampleHost, _ request) (feature.Intent[sampleHost], error) {
			prepared = h.page
			if h.page == second.id {
				return nil, fmt.Errorf("wrapped: %w", &feature.Rejection{Code: "sample_code", Message: "no"})
			}
			return sampleIntent{}, nil
		})},
	}, func(target availabilityContext) sampleHost {
		return sampleHost{featureHost{target.App}, target.page.id}
	})
	bound.rules[0].unavailable(availabilityContext{App: a, owner: a.current(), page: second, args: cmdexec.Args{Path: "file"}}, commandDefinition{UICommandSpec: UICommandSpec{ID: "sample.run"}})
	if asked != second.id+" sample.run file" {
		t.Fatal("the rule was asked about", asked)
	}
	prepare := bound.commands[0].route.prepare
	if _, err := prepare(a, UICommandRequest{}, cmdexec.Args{}); err != nil || prepared != first.id {
		t.Fatal(prepared, err)
	}
	_, err := prepare(a, UICommandRequest{Arguments: json.RawMessage(`{"page":"second"}`)}, cmdexec.Args{Page: second.id})
	if prepared != second.id || rejectionCode(err) != "sample_code" {
		t.Fatal(prepared, err)
	}
	prepared = ""
	if _, err := prepare(a, UICommandRequest{}, cmdexec.Args{Page: "gone"}); err == nil || prepared != "" {
		t.Fatal("a closed page reached the feature", err)
	}
}

func TestFeatureCommandLeavesUndoAloneAndStartsNoTask(t *testing.T) {
	a, _, _ := readingFixture(t)
	k, err := cmdkernel.New(t.Context(), cmdkernel.Start{ExecutionID: "run", CommandID: "about.link"})
	if err != nil {
		t.Fatal(err)
	}
	e := cmdexec.New(cmdexec.Result{RequestID: "run", CommandID: "about.link"}, k, &sampleIntent{})
	a.current().undo.cancel = func() { t.Error("canceled an undo") }
	a.commands.active = e
	a.prepareCommandSteering(e, "", nil)
	a.commands.active, a.current().undo.cancel = nil, nil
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
		for _, c := range f.commands {
			d, ok := findCommand(c.ID)
			if !ok || d.handler != featureHandler(c.ID) {
				t.Fatal("the command list leaves out", c.ID)
			}
			listed[string(d.handler)] = true
		}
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
	records := map[string]any{"AppPageSidebar": workspacesnapshot.AppPageSidebar{}}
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
				fillSample(filled.FieldByIndex(field.Index))
				raw, err := json.Marshal(filled.Interface())
				if err != nil {
					t.Fatal(err)
				}
				again, err := p.Reload(raw)
				if err != nil || string(again) != string(raw) {
					t.Fatalf("%s is lost on restore: %s %s %v", key, raw, again, err)
				}
				whole := reflect.New(reflect.TypeOf(record))
				if err := json.Unmarshal(raw, whole.Interface()); err != nil {
					t.Fatal(err)
				}
				if a, b := marshalText(t, filled.FieldByIndex(field.Index)), marshalText(t, whole.Elem().FieldByIndex(kept.Index)); a != b {
					t.Fatal("the workspace file writes the field differently", key, a, b)
				}
			}
		}
	}
}

func marshalText(t *testing.T, v reflect.Value) string {
	t.Helper()
	raw, err := json.Marshal(v.Interface())
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func fillSample(v reflect.Value) {
	switch v.Kind() {
	case reflect.String:
		v.SetString("sample")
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
		fillSample(v.Elem())
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fillSample(v.Index(0))
	case reflect.Map:
		key, value := reflect.New(v.Type().Key()).Elem(), reflect.New(v.Type().Elem()).Elem()
		fillSample(key)
		fillSample(value)
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(key, value)
	case reflect.Struct:
		for i := range v.NumField() {
			fillSample(v.Field(i))
		}
	}
}
