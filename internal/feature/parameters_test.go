package feature

import (
	"reflect"
	"testing"
)

func TestDeclaredParametersMatchTheFeatureDecoder(t *testing.T) {
	type item struct {
		Value string `json:"v"`
	}
	type request struct {
		Word    *string  `json:"word,omitempty"`
		Count   uint64   `json:"count"`
		Offset  int      `json:"offset"`
		On      bool     `json:"on"`
		Names   []string `json:"names"`
		Item    item     `json:"one"`
		Items   []item   `json:"many"`
		Hidden  string   `json:"-"`
		Ignored string
		Label   []int `json:"ints"`
	}
	model := reflect.TypeFor[request]()
	field := Parameter{Name: "v", Title: "value", Type: "string", Enum: []string{"v"}}
	good := []Parameter{
		{Name: "word", Title: "word", Type: "string", Enum: []string{"a", "b"}},
		{Name: "count", Title: "count", Type: "integer"}, {Name: "offset", Title: "offset", Type: "integer"}, {Name: "on", Title: "on", Type: "boolean"},
		{Name: "names", Title: "names", Type: "string[]"}, {Name: "one", Title: "one", Type: "object", Fields: []Parameter{field}}, {Name: "many", Title: "many", Type: "object[]", Fields: []Parameter{field}},
	}
	if err := ValidateParameters(good, model); err != nil {
		t.Fatal(err)
	}
	bad := func(p ...Parameter) {
		t.Helper()
		if ValidateParameters(p, model) == nil {
			t.Error("accepted", p)
		}
	}
	bad(good[0], good[0])
	bad(good[5], good[5])
	bad(good[6], good[6])
	hidden := reflect.StructOf([]reflect.StructField{{Name: "hidden", PkgPath: "example", Type: reflect.TypeFor[string](), Tag: `json:"hidden"`}})
	if err := ValidateParameters([]Parameter{{Name: "hidden", Title: "internal", Type: "string"}}, hidden); err == nil {
		t.Error("private argument")
	}
	if err := ValidateParameters([]Parameter{{Name: "", Title: "empty", Type: "string"}}, model); err == nil || err.Error() != "missing or duplicate parameter: " {
		t.Error(err)
	}
	for _, name := range []string{"", "unknown", "-", "Ignored"} {
		p := good[0]
		p.Name = name
		bad(p)
	}
	for _, enum := range [][]string{{""}, {"a", "a"}} {
		p := good[0]
		p.Enum = enum
		bad(p)
	}
	for _, p := range good {
		other := p
		other.Name = "on"
		if p.Name == "on" {
			other.Name = "word"
		}
		bad(other)
		other = p
		other.Title = " "
		bad(other)
		other = p
		other.Type = "unsupported"
		bad(other)
		other = p
		other.Fields = []Parameter{{Name: "bad", Title: "bad", Type: "string"}}
		bad(other)
		if p.Type != "string" && p.Type != "object" {
			other = p
			other.Enum = []string{"one"}
			bad(other)
		}
		if p.Type == "object" || p.Type == "object[]" {
			other = p
			other.Fields = nil
			bad(other)
			other = p
			other.Name = "ints"
			bad(other)
		}
	}
	bad(Parameter{Name: "ints", Title: "test", Type: "string[]"})
	type recursive struct {
		Next  *recursive `json:"next"`
		Value string     `json:"v"`
	}
	for i := 0; i < 9; i++ {
		field = Parameter{Name: "next", Title: "next", Type: "object", Fields: []Parameter{field}}
		if err := ValidateParameters([]Parameter{field}, reflect.TypeFor[recursive]()); (err != nil) != (i == 8) {
			t.Error("depth", i, err)
		}
	}
}

func TestCompositionAndConcreteParameterRegistration(t *testing.T) {
	if (Definition{Windows: windowHandoffLimit}).ValidParticipation(false) || (Definition{Windows: DismissCommandPanel}).ValidParticipation(true) || (Definition{ActivityVisit: true}).ValidParticipation(true) {
		t.Fatal("invalid window handoff")
	}
	d := Definition{Sequence: Grouped}
	if d.ValidParticipation(false) || d.ValidParticipation(true) {
		t.Fatal("group with no inverse")
	}
	d.Undo = "select"
	d.Group = GroupCondition{Argument: "kind", Check: func(string) error { return nil }}
	if d.ValidParticipation(false) {
		t.Fatal("unknown group selector")
	}
	d.Parameters = []Parameter{{Name: "kind", Type: "string", Enum: []string{"a"}}}
	if !d.ValidParticipation(false) {
		t.Fatal("valid group selector")
	}
	d.Sequence = Standalone
	if d.ValidParticipation(false) {
		t.Fatal("standalone with a group condition")
	}
	fields := []Parameter{{Name: "position", Title: "offset", Type: "integer"}, {Name: "limit", Title: "limit", Type: "integer"}}
	model := reflect.TypeFor[struct {
		Position int    `json:"position"`
		Limit    uint64 `json:"limit"`
	}]()
	if err := ValidateParameters(fields, model); err != nil || !fields[0].NativeInt || fields[1].NativeInt {
		t.Fatal(fields, err)
	}
	fields[1].AllowBlank = true
	if err := ValidateParameters(fields, model); err == nil {
		t.Fatal("integer treated as draft text")
	}
}
