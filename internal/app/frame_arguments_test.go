package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func benchmarkCommandValues() []uiCommandArgs {
	return []uiCommandArgs{
		{},
		{Repository: "repo", Page: "page001", Target: "history", Path: "src/internal/history.go"},
		{Visible: uiBool(false), CaseSensitive: uiBool(true), Query: uiText("a<&>🧪\u2028\xff"), Enabled: uiBool(false), Mode: "both"},
		{Folds: "a", Fields: []commandFormField{{Name: "name", Value: "<value>"}, {Name: "path", Value: "/a"}}, Commits: []string{strings.Repeat("a", 40), strings.Repeat("f", 64)}, Ranges: []historySelectionRange{{First: "first", Last: "last"}}, TreeChanges: []directoryChange{{Target: "ab", Expanded: true}}},
		{present: map[string]bool{"line": true}, Repository: "R", Page: "document"},
		{Line: "21", present: map[string]bool{"line": true}, Query: uiText(""), RequestID: "A"},
	}
}
func TestSerializedCommandArgsAreDetached(t *testing.T) {
	values := benchmarkCommandValues()
	var keep [][]byte
	for _, v := range values {
		keep = append(keep, commandArguments(v))
	}
	check := func(i int, v uiCommandArgs) {
		data, key := controlArguments(v)
		original, _ := json.Marshal(v)
		wire := original
		if v.Line == "" && v.present["line"] {
			wire, _ = json.Marshal(struct {
				uiCommandArgs
				Line string `json:"line"`
			}{uiCommandArgs: v})
		}
		if !bytes.Equal(data, wire) || key != fmt.Sprintf("%x", sha256.Sum256(original)) || !bytes.Equal(keep[i], wire) {
			t.Errorf("command %d changed bytes or key", i)
		}
		if len(data) > 0 {
			data[0] = '!'
		}
	}
	var wg sync.WaitGroup
	for n := range 8 {
		wg.Go(func() {
			for k := range 128 {
				i := (n + k) % len(values)
				check(i, values[i])
			}
		})
	}
	wg.Wait()
	for i, v := range values {
		check(i, v)
	}
}
func BenchmarkFrameCommandEncoding(b *testing.B) {
	values := benchmarkCommandValues()
	for i, name := range []string{"empty", "target", "query", "nested", "clear"} {
		b.Run(name, func(b *testing.B) {
			v := values[i]
			b.ReportAllocs()
			for b.Loop() {
				data, key := controlArguments(v)
				if len(data) == 0 || len(key) != 64 {
					b.Fatal("empty output")
				}
			}
		})
	}
	b.Run("shortcuts", func(b *testing.B) {
		a := stateScaleFixture("history", 1)
		n := len(a.projectShortcuts().bindings)
		if n == 0 {
			b.Fatal("no bindings")
		}
		b.ReportAllocs()
		for b.Loop() {
			if len(a.projectShortcuts().bindings) != n {
				b.Fatal("changed shortcuts")
			}
		}
	})
}

func TestCommandArgumentEncodingPreservesEveryField(t *testing.T) {
	var args uiCommandArgs
	value := reflect.ValueOf(&args).Elem()
	for i := 0; i < value.NumField(); i++ {
		field := value.Field(i)
		if !field.CanSet() {
			continue
		}
		switch field.Kind() {
		case reflect.String:
			field.SetString("field<&>\u2028\xff")
		case reflect.Pointer:
			field.Set(reflect.New(field.Type().Elem()))
		case reflect.Slice:
			field.Set(reflect.MakeSlice(field.Type(), 1, 1))
		default:
			t.Fatal("new field needs a sample", value.Type().Field(i).Name)
		}
	}
	args.automaticUpdate = true
	args.domainRaw = json.RawMessage(`{"private":true}`)
	args.present = map[string]bool{"line": true}
	for _, line := range []string{"42", ""} {
		args.Line = line
		wire, err := json.Marshal(&args)
		if err != nil {
			t.Fatal(err)
		}
		keyInput, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		if line == "" {
			wire, err = json.Marshal(struct {
				uiCommandArgs
				Line string `json:"line"`
			}{uiCommandArgs: args})
			if err != nil {
				t.Fatal(err)
			}
		}
		data, key := controlArguments(args)
		if !bytes.Equal(data, wire) || !bytes.Equal(commandArguments(args), wire) || key != fmt.Sprintf("%x", sha256.Sum256(keyInput)) {
			t.Fatal("typed command and control differ from the original encoding")
		}
	}
	buf := argumentBuffers.Get().(*commandArgumentBuffer)
	if !reflect.ValueOf(*buf).IsZero() {
		t.Fatal("argument pool retained a request")
	}
	argumentBuffers.Put(buf)
}
