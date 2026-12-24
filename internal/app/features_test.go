package app

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/workspacesnapshot"
)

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
