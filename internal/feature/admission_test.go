package feature

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
)

func TestAdmissionValidatesSchemaAndPreservesSelectors(t *testing.T) {
	type payload struct {
		cmdexec.Address
		Panel   string `json:"panel"`
		Kind    string `json:"kind"`
		Scope   string `json:"scope"`
		Visible bool   `json:"visible"`
	}
	params := []Parameter{{Name: "repository", Type: "string"}, {Name: "page", Type: "string"}, {Name: "panel", Type: "string"}, {Name: "kind", Type: "string"}, {Name: "scope", Type: "string"}, {Name: "visible", Type: "boolean"}}
	prototype := reflect.TypeFor[payload]()
	raw := json.RawMessage(`{"repository":"r","page":"p","panel":"detail","kind":"row","scope":"file","visible":false}`)
	for _, explicit := range []bool{true, false} {
		v, err := ParseCommandInput(raw, params, 0, prototype, true, explicit)
		if err != nil || string(v.DomainRaw) != string(raw) || v.Address() != (cmdexec.Address{Repository: "r", Page: "p"}) || !v.Present["visible"] || v.Present["absent"] {
			t.Fatal(v, err)
		}
		needs := v.NeedsPage(false, func(panel, scope, kind string) bool { return panel == "detail" && scope == "file" && kind == "row" })
		if needs != explicit || !v.NeedsPage(true, nil) {
			t.Fatal("incorrect selector policy", v)
		}
	}
	empty, err := ParseCommandInput(nil, params, 0, prototype, false, false)
	if err != nil || string(empty.DomainRaw) != "{}" || empty.Present == nil {
		t.Fatal(empty, err)
	}
	for _, input := range []string{`{"visible":"false"}`, `{"page":1}`, `{"extra":null}`} {
		if _, err := ParseCommandInput([]byte(input), params, 0, prototype, false, false); err == nil {
			t.Fatal(input)
		}
	}
	if _, err := ParseCommandInput(raw, params, 0, nil, false, false); err == nil {
		t.Fatal("missing request declaration")
	}
	if _, err := ParseCommandInput(raw, params, 0, reflect.TypeFor[cmdexec.Address](), true, false); err == nil {
		t.Fatal("bypassed immediate decode")
	}
	if _, err := ParseCommandInput([]byte(`{"page":2}`), []Parameter{{Name: "page"}}, 0, prototype, false, false); err == nil {
		t.Fatal("invalid target type")
	}
}
func TestNamedTargetPrecedesForegroundAvailability(t *testing.T) {
	empty := CommandInput{}
	if e := empty.Admit(true, AdmitForeground, nil, nil); e == nil || e.Code != "invalid_arguments" {
		t.Fatal(e)
	}
	named := CommandInput{Repository: "r", Page: "p"}
	resolve := func(a cmdexec.Address) error {
		if a != named.Address() {
			t.Fatal(a)
		}
		return nil
	}
	if e := named.Admit(true, AdmitExplicitOwner, resolve, nil); e != nil {
		t.Fatal(e)
	}
	if e := named.Admit(true, AdmitForeground, func(cmdexec.Address) error { return errors.New("gone") }, nil); e == nil || e.Code != "invalid_target" || e.Message != "gone" {
		t.Fatal(e)
	}
	if e := empty.Admit(false, AdmitExplicitOwner, nil, func() string { return "closed" }); e == nil || e.Code != "unavailable" || e.Message != "closed" {
		t.Fatal(e)
	}
}

func TestAddressFieldsOnlyReflectTheDeclaredCommandSchema(t *testing.T) {
	for mask := 0; mask < 4; mask++ {
		params := []Parameter{{Name: "source"}, {Name: "scope"}, {Name: "Page"}}
		if mask&1 != 0 {
			params = append(params, Parameter{Name: "repository"})
		}
		if mask&2 != 0 {
			params = append(params, Parameter{Name: "page"})
		}
		repo, page := AddressFields(params)
		if repo != (mask&1 != 0) || page != (mask&2 != 0) {
			t.Fatal(mask, repo, page)
		}
	}
	if r, p := AddressFields(nil); r || p {
		t.Fatal("global command acquired an address")
	}
}
