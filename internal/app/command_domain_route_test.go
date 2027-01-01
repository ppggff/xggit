package app

import (
	"encoding/json"
	"errors"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
)

func TestDomainRequestExtendsRegistrationWithoutSharedArgumentFields(t *testing.T) {
	type request struct {
		FutureOption string `json:"futureOption"`
		Count        bool   `json:"count"`
	}
	called := false
	sample := feature.NewCommand(feature.Definition{
		ID: "domain.example", Title: "Domain example", Action: "sample", Admission: feature.AdmitResolved,
		Availability: availableBase, State: stateSettingsDraft, Result: feature.ResultAuxiliary,
		Outcomes:   feature.Publishes("domain.accepted"),
		Parameters: []feature.Parameter{{Name: "futureOption", Title: "Option", Type: "string", Required: true}, {Name: "count", Title: "Domain boolean", Type: "boolean", Required: true}},
	}, func(h featureHost, v request) (feature.Intent[featureHost], error) {
		called = true
		if v.FutureOption != "independent" || !v.Count {
			t.Fatal("domain request was decoded through shared union", v)
		}
		return testDomainIntent{}, nil
	})
	bound := bindFeature(feature.Feature[featureHost]{Name: "sample", Commands: []feature.Command[featureHost]{sample}}, func(t availabilityContext) featureHost { return featureHost{t.App} }).commands[0]
	d, route := bound.command(), bound.route
	formalCommandRoutes[d.handler] = route
	t.Cleanup(func() { delete(formalCommandRoutes, d.handler) })
	registry, err := registerCommands([]commandDefinition{d})
	if err != nil {
		t.Fatal(err)
	}
	d = registry.definitions[0]
	raw := json.RawMessage(`{"futureOption":"independent","count":true}`)
	args, err := parseCommandArguments(d, raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := route.prepare(&App{}, UICommandRequest{ID: d.ID, Arguments: raw}, args); err != nil || !called {
		t.Fatal("domain route did not prepare", err)
	}
	for _, raw := range []string{`{"count":true}`, `{"futureOption":"independent","count":true,"unknown":1}`, `{"futureOption":"independent","count":"wrong type"}`} {
		called = false
		args, err := parseCommandArguments(d, json.RawMessage(raw))
		if err == nil {
			_, err = route.prepare(&App{}, UICommandRequest{ID: d.ID, Arguments: json.RawMessage(raw)}, args)
		}
		if err == nil || called {
			t.Fatal("invalid arguments reached domain preparation", raw)
		}
	}
}

func TestDomainRequestPreservesInvalidArgumentsCode(t *testing.T) {
	a, _, _ := operationFixture(t)
	for _, tc := range []struct{ id, raw string }{
		{"activity.panel", `{"visible":"wrong"}`},
		{"repo.browse", `{"mode":"hidden","enabled":"wrong"}`},
		{"repo.browse", `{"mode":"select","unexpected":"value"}`},
		{"settings.edit", `{"fields":[{"name":"font"}]}`},
	} {
		before := a.commands.Len()
		got := a.ExecuteUICommand(a.pageCommandRequest(tc.id, tc.raw))
		if got.Error == nil || got.Error.Code != "invalid_arguments" || a.commands.Len() != before {
			t.Fatalf("%s: malformed request reached execution: %+v", tc.id, got)
		}
	}
}

// Exercise the one-use boundary without an application, a window or a task.
func TestPreparationAppliesOnlyItsOwnExecutionOnce(t *testing.T) {
	const id = "domain.example"
	var absent *preparedCommand
	if absent.readyFor(id) || absent.apply(nil, &cmdexec.Execution{}) == nil {
		t.Fatal("a missing preparation can run")
	}
	prepare := func() *preparedCommand {
		return prepareFeatureIntent(id, featureHost{}, testDomainIntent{}, commandInvocation{})
	}
	p := prepare()
	incomplete := prepare()
	incomplete.id = ""
	if incomplete.readyFor("") {
		t.Fatal("accepted a missing command ID")
	}
	incomplete = prepare()
	incomplete.run = nil
	if incomplete.readyFor(id) {
		t.Fatal("accepted a missing operation")
	}
	errUnavailable := errors.New("start failed")
	var empty preparedCommand
	if empty.readyFor(id) || empty.apply(nil, &cmdexec.Execution{}) == nil {
		t.Fatal("an empty preparation can run")
	}
	begin := p.begin
	first := true
	p.begin = func(r cmdexec.Result) (*cmdexec.Execution, error) {
		if p.readyFor(id) {
			t.Fatal("reentrant start")
		}
		if first {
			first = false
			return nil, errUnavailable
		}
		return begin(r)
	}
	if _, err := p.start(cmdexec.Result{RequestID: "failed", CommandID: id}); err != errUnavailable || !p.readyFor(id) {
		t.Fatal("failed start lost the preparation", err)
	}
	before := *p
	result := cmdexec.Result{RequestID: "request", CommandID: id}
	e, err := p.start(result)
	if err != nil {
		t.Fatal(err)
	}
	defer e.Kernel.FinishBody(nil)
	if duplicate, err := before.start(result); err == nil {
		duplicate.Kernel.FinishBody(nil)
		t.Error("copy started the same preparation twice")
	}
	after := *p
	original := *e
	for name, change := range map[string]func(){
		"missing kernel": func() { e.Kernel = nil },
		"query":          func() { e.Observation = true },
		"untyped":        func() { *e = cmdexec.Execution{Result: e.Result, Kernel: e.Kernel} },
		"request":        func() { e.Result.RequestID = "another" },
		"command":        func() { e.Result.CommandID = "another" },
	} {
		change()
		if p.apply(nil, e) == nil {
			t.Fatal("ran with", name)
		}
		*e = original
	}
	if err := p.apply(nil, e); err != nil {
		t.Fatal(err)
	}
	if p.apply(nil, nil) == nil || p.apply(nil, e) == nil {
		t.Fatal("replayed the operation")
	}
	if after.apply(nil, e) == nil || before.apply(nil, e) == nil {
		t.Error("copy replayed a submitted operation")
	}
}

type testDomainIntent struct{}

func (testDomainIntent) Start(featureHost) (feature.Start, error)    { return feature.Start{}, nil }
func (testDomainIntent) Apply(featureHost, *cmdexec.Execution) error { return nil }
