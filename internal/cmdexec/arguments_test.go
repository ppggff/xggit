package cmdexec

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func TestCommandArgumentEncodingPreservesEveryField(t *testing.T) {
	var args Args
	value := reflect.ValueOf(&args).Elem()
	for i := 0; i < value.NumField(); i++ {
		field := value.Field(i)
		if value.Type().Field(i).Tag.Get("json") == "-" {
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
	args.AutomaticUpdate = true
	args.DomainRaw = json.RawMessage(`{"private":true}`)
	args.Present = map[string]bool{"line": true}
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
				Args
				Line string `json:"line"`
			}{Args: args})
			if err != nil {
				t.Fatal(err)
			}
		}
		data, key := EncodeControlArgs(args)
		if !bytes.Equal(data, wire) || !bytes.Equal(EncodeArgs(args), wire) || key != fmt.Sprintf("%x", sha256.Sum256(keyInput)) {
			t.Fatal("typed command and control differ from the original encoding")
		}
	}
	buf := argsBuffers.Get().(*argsBuffer)
	if !reflect.ValueOf(*buf).IsZero() {
		t.Fatal("argument pool retained a request")
	}
	argsBuffers.Put(buf)
}
