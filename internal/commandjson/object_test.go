package commandjson

import (
	"bytes"
	"encoding/json"
	"reflect"
	"testing"
)

func TestObjectDoesNotNormalizeAmbiguousInput(t *testing.T) {
	for _, s := range []string{
		`{"a":1,"a":2}`, `{"a":null,"\u0061":1}`, `{"x":1,"y":2}{}`, `{"x":1,"y":2]`,
		`{"x":1,"y":2,}`, `{"x":1,"y":}`, `{"x":1,"y":2`, `{"x":1,:::}`, `[{"a":1,"b":2}]`,
	} {
		if v, err := Object([]byte(s)); err == nil || v != nil {
			t.Fatal(s, v)
		}
	}
	for _, s := range []string{`{}`, `{"query":"a:b"}`, `{"x":"a:b,\"x\":2","list":[{"a":"x"}],"n":18446744073709551615}`} {
		actual, err := Object([]byte(s))
		var expected map[string]json.RawMessage
		if err != nil || json.Unmarshal([]byte(s), &expected) != nil || len(expected) != len(actual) {
			t.Fatal(s, err)
		}
		for k, v := range expected {
			if string(actual[k]) != string(v) {
				t.Fatal(k, actual)
			}
		}
	}
}

func FuzzObjectFields(f *testing.F) {
	for _, raw := range []string{
		`{}`, `{  }`, `{"":34,"n":-0.1e3}`, `{"nested":[{"a":1},{"a":2}],"s":"a,]\"}b"}`,
		`{"a":1,"\u0061":null}`, `{"\\":1,"\u005C":2}`, "{\"a\":\"\\t\"}", `null`, `["a"]`, `{"s":`,
		" {\"\\uD83D\\uDE00\":1,\"😀\":2} ", "{\n\"x\"\t:\r\n [ {},{},\"x\\\\y\" ], \"other\": true }", "{\"\xff\":1}",
	} {
		f.Add([]byte(raw))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		fields, err := Object(data)
		var decoded map[string]json.RawMessage
		valid := json.Unmarshal(data, &decoded) == nil && decoded != nil
		if valid {
			d := json.NewDecoder(bytes.NewReader(data))
			_, _ = d.Token()
			count := 0
			for d.More() {
				_, _ = d.Token()
				var item json.RawMessage
				if e := d.Decode(&item); e != nil {
					t.Fatal(e)
				}
				count++
			}
			valid = count == len(decoded)
		}
		if (err == nil) != valid {
			t.Fatalf("unexpected acceptance: %q %v", data, err)
		}
		if !valid {
			return
		}
		clear(data)
		if !reflect.DeepEqual(fields, decoded) {
			t.Fatalf("raw members differ: %q vs %q", fields, decoded)
		}
	})
}
