package app

import (
	"encoding/json"
	"testing"
	"xggit/internal/feature"
)

func TestDomainRequestExtendsRegistrationWithoutSharedArgumentFields(t *testing.T) {
	type request struct {
		FutureOption string `json:"futureOption"`
		Count        bool   `json:"count"`
	}
	const handler commandHandler = "test-domain"
	called := false
	route := requestCommandRoute(commandIDs("domain.example"), []feature.ResultID{feature.ResultAuxiliary},
		func(_ *App, _ string, v request) (*auxiliaryIntent, error) {
			called = true
			if v.FutureOption != "independent" || !v.Count {
				t.Fatal("domain request was decoded through shared union", v)
			}
			return &auxiliaryIntent{}, nil
		}, (*App).newAuxiliaryExecution, (*App).applyAuxiliary, func(*auxiliaryIntent, request) commandInvocation { return commandInvocation{} })
	formalCommandRoutes[handler] = route
	t.Cleanup(func() { delete(formalCommandRoutes, handler) })
	d := registryTestDefinition()
	d.ID, d.handler = "domain.example", handler
	d.Parameters = []feature.Parameter{{Name: "futureOption", Title: "Option", Type: "string", Required: true}, {Name: "count", Title: "Domain boolean", Type: "boolean", Required: true}}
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
		before := len(a.commands.order)
		got := a.ExecuteUICommand(a.pageCommandRequest(tc.id, tc.raw))
		if got.Error == nil || got.Error.Code != "invalid_arguments" || len(a.commands.order) != before {
			t.Fatalf("%s: malformed request reached execution: %+v", tc.id, got)
		}
	}
}
