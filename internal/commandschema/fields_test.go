package commandschema

import (
	"fmt"
	"strconv"
	"testing"
)

func TestFieldTypesAndLimitsAreShared(t *testing.T) {
	maxNative := strconv.FormatUint(uint64(^uint(0)>>1), 10)
	overflow := strconv.FormatUint(uint64(^uint(0)>>1)+1, 10)
	for _, tc := range []struct {
		p              Parameter
		valid, invalid []string
	}{
		{Parameter{Name: "p", Type: "integer"}, []string{"0", maxNative, "18446744073709551615"}, []string{"-1", "-0", "1.0", "18446744073709551616", `"2"`}},
		{Parameter{Name: "p", Type: "integer", NativeInt: true}, []string{"0", maxNative}, []string{overflow, "18446744073709551615", "-1"}},
		{Parameter{Name: "p", Type: "boolean"}, []string{"true", "false"}, []string{`"false"`, "2"}},
		{Parameter{Name: "p", Type: "object[]", Fields: []Parameter{{Name: "on", Type: "boolean", Required: true}}}, []string{`[]`, `[{"on":false}]`}, []string{`[{}]`, `[{"on":false},{"on":null}]`, `[{"on":true,"on":true}]`}},
		{Parameter{Name: "p", Type: "string[]"}, []string{`[]`, `["","text"]`}, []string{`[null]`, `[0]`}},
		{Parameter{Name: "p", Type: "object", Fields: []Parameter{{Name: "a", Type: "string"}}}, []string{`{}`}, []string{`[]`, `{"a":"ok","a":"ok"}`, `{"a":true}`}},
		{Parameter{Name: "p", Type: "future"}, nil, []string{`true`}},
	} {
		for i, items := range [][]string{tc.valid, append(tc.invalid, "null")} {
			for _, value := range items {
				raw := []byte(fmt.Sprintf(`{"p":%s}`, value))
				_, direct := SubmittedFields(raw, []Parameter{tc.p}, 0)
				_, input := InputFields(raw, []Parameter{tc.p})
				literal := LiteralValue(tc.p, []byte(value))
				if (direct == nil) != (i == 0) || (literal == nil) != (i == 0) || (input == nil) != (i == 0) {
					t.Errorf("%s %q: %v / %v / %v", tc.p.Type, value, direct, input, literal)
				}
			}
		}
	}
}

func TestDiagnosticsFollowDeclarationOrder(t *testing.T) {
	params := []Parameter{{Name: "second", Type: "string"}, {Name: "first", Type: "string"}}
	for _, raw := range []string{`{"first":1,"second":true}`, `{"second":false,"first":null}`} {
		for range 96 {
			if _, err := SubmittedFields([]byte(raw), params, 0); err == nil || err.Error() != "参数需要文字：second" {
				t.Fatal(raw, err)
			}
		}
	}
	for _, raw := range []string{`{"z":1,"a":2}`, `{"a":1,"z":2}`} {
		if _, err := SubmittedFields([]byte(raw), params, 0); err == nil || err.Error() != "未知参数：a" {
			t.Fatal(raw, err)
		}
	}
}

// Compare the fast member index with an independent streaming decoder,
// including escaped key aliases, nested delimiters and invalid documents.
