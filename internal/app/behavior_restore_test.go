package app

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/gitread"
)

// savedLeaves calls visit for every value inside v. set writes one that differs
// from the present value, creating what holds it.
func savedLeaves(v reflect.Value, path string, visit func(path string, set func())) {
	switch v.Kind() {
	case reflect.Pointer:
		at := v
		if v.IsNil() {
			at = reflect.New(v.Type().Elem())
		}
		savedLeaves(at.Elem(), path, func(path string, set func()) {
			visit(path, func() { set(); v.Set(at) })
		})
	case reflect.Struct:
		for i := range v.NumField() {
			f := v.Type().Field(i)
			// As in encoding/json, an embedded struct counts whatever its name.
			if !f.IsExported() && !(f.Anonymous && f.Type.Kind() == reflect.Struct) || f.Tag.Get("json") == "-" {
				continue
			}
			name := strings.TrimPrefix(path+"."+f.Name, ".")
			if f.Anonymous {
				name = path
			}
			savedLeaves(v.Field(i), name, visit)
		}
	default:
		visit(path, func() { changeSaved(v) })
	}
}

func changeSaved(v reflect.Value) {
	switch v.Kind() {
	case reflect.Bool:
		v.SetBool(!v.Bool())
	case reflect.Int, reflect.Int64, reflect.Int32, reflect.Int8:
		v.SetInt(v.Int() + 1)
	case reflect.Uint, reflect.Uint64, reflect.Uint32, reflect.Uint8:
		v.SetUint(v.Uint() + 1)
	case reflect.Float32, reflect.Float64:
		v.SetFloat(v.Float() + 1.5)
	case reflect.String:
		v.SetString("changed")
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		changeSaved(v.Elem())
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				changeSaved(v.Field(i))
			}
		}
	case reflect.Slice:
		item := reflect.New(v.Type().Elem()).Elem()
		changeSaved(item)
		v.Set(reflect.Append(reflect.MakeSlice(v.Type(), 0, 1), item))
	case reflect.Map:
		item := reflect.New(v.Type().Elem()).Elem()
		changeSaved(item)
		m := reflect.MakeMap(v.Type())
		m.SetMapIndex(reflect.ValueOf("changed").Convert(v.Type().Key()), item)
		v.Set(m)
	}
}

// Restoring a saved page and saving it again must keep the same fields, one by
// one and for every kind of page. No repository is read.
func TestRecordedPageRestore(t *testing.T) {
	raw, err := os.ReadFile("testdata/behavior/old/workspace.json")
	if err != nil {
		t.Fatal(err)
	}
	var state workspaceState
	if err := json.Unmarshal(raw, &state); err != nil {
		t.Fatal(err)
	}
	repo := gitread.Placeholder("/repository")
	restored := func(v savedPage) map[string]string {
		t.Helper()
		p := newPage(repo, v.Title, v.Kind)
		applyPageInputs(p, v)
		saved := capturePage(p)
		slices.Sort(saved.Selected) // sets
		slices.Sort(saved.OpenDirs)
		raw, err := json.Marshal(saved)
		if err != nil {
			t.Fatal(err)
		}
		var value any
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatal(err)
		}
		return flatten(value)
	}
	copied := func(v savedPage) savedPage {
		t.Helper()
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var out savedPage
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	results := map[string]map[string][]string{} // field, what changed, page kinds
	seen := map[string]bool{}
	for _, base := range state.Sessions[0].Pages {
		if seen[string(base.Kind)] {
			continue
		}
		seen[string(base.Kind)] = true
		base.Path = repo.Path
		before := restored(copied(base))
		var paths []string
		v := copied(base)
		savedLeaves(reflect.ValueOf(&v).Elem(), "", func(path string, _ func()) { paths = append(paths, path) })
		for _, want := range paths {
			if want == "Kind" || want == "Path" {
				continue
			}
			v := copied(base)
			savedLeaves(reflect.ValueOf(&v).Elem(), "", func(path string, set func()) {
				if path == want {
					set()
				}
			})
			after := restored(v)
			var changed []string
			for _, key := range slices.Sorted(maps.Keys(union(before, after))) {
				if before[key] != after[key] {
					changed = append(changed, key+"="+after[key])
				}
			}
			result := strings.Join(changed, " ")
			if result == "" {
				result = "-"
			}
			if results[want] == nil {
				results[want] = map[string][]string{}
			}
			results[want][result] = append(results[want][result], string(base.Kind))
		}
	}
	var out strings.Builder
	for _, path := range slices.Sorted(maps.Keys(results)) {
		fmt.Fprintln(&out, path)
		for _, result := range slices.Sorted(maps.Keys(results[path])) {
			fmt.Fprintf(&out, "  %s: %s\n", strings.Join(results[path][result], ","), result)
		}
	}
	compareText(t, filepath.Join("testdata/behavior", "page-restore.txt"), out.String())
}

func union(a, b map[string]string) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		out[k] = true
	}
	for k := range b {
		out[k] = true
	}
	return out
}

// flatten lists the values by path. An empty value reads the same as none.
func flatten(value any) map[string]string {
	out := map[string]string{}
	var walk func(string, any)
	walk = func(path string, value any) {
		if object, ok := value.(map[string]any); ok {
			for k, v := range object {
				walk(strings.TrimPrefix(path+"."+k, "."), v)
			}
			return
		}
		raw, _ := json.Marshal(value)
		if text := string(raw); !slices.Contains([]string{"0", `""`, "false", "null", "[]"}, text) {
			out[path] = text
		}
	}
	walk("", value)
	return out
}
