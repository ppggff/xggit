package commandschema

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestBuiltinInputsKeepThePublicValidationOrder(t *testing.T) {
	for _, id := range []string{"a.z", "0-9", "ab_cd", "a-b.c_d", "za.09"} {
		if !BuiltinID(id) {
			t.Error(id)
		}
	}
	for _, id := range []string{"", "a.", ".a", "a..b", "A", "a:1", "a b", "å", "/"} {
		if BuiltinID(id) {
			t.Error(id)
		}
	}
	inner := Parameter{Name: "item", Type: "string", Required: true, Enum: []string{"a"}}
	nested := []Parameter{{Name: "one", Type: "object", Fields: []Parameter{inner}}}
	copied := CloneParameters(nested)
	copied[0].Fields[0].Enum[0] = "changed"
	copied[0].Fields[0].Name = "field"
	copied[0].Name = "two"
	if nested[0].Fields[0].Enum[0] != "a" || nested[0].Fields[0].Name != "item" || nested[0].Name != "one" || CloneParameters(nil) != nil || CloneParameters([]Parameter{}) == nil {
		t.Fatal(nested)
	}
	if _, err := SubmittedFields([]byte(`{"one":{"item":"bad"}}`), nested, 0); err == nil || err.Error() != "item：不在允许的选项中" {
		t.Error(err)
	}
	if _, err := SubmittedFields([]byte(`{"one":{"item":"a"}}`), nested, 0); err != nil {
		t.Error(err)
	}
	for _, tc := range []struct{ kind, raw, reason string }{
		{"string", `null`, "参数不能为 null：p"}, {"string", `false`, "参数需要文字：p"}, {"string", `" "`, "参数不能为空：p"}, {"string", `"b"`, "参数值无效：p"}, {"string", `"a"`, ""},
		{"object", `[]`, "参数需要对象：p"}, {"object", `{}`, ""}, {"object[]", `[false]`, "数组项需要对象：p"}, {"object[]", `[null]`, "数组项不能为 null：p"},
		{"object[]", `[{"unknown":true}]`, "命令参数类型无效"}, {"string[]", `true`, "参数需要 JSON 数组：p"}, {"string[]", `[false]`, "数组项需要文字：p"}, {"string[]", `[null]`, "数组项不能为 null：p"}, {"string[]", `[""]`, ""},
	} {
		p := Parameter{Name: "p", Type: tc.kind, Required: true}
		if p.Type == "string" {
			p.Enum = []string{"a"}
		}
		values, err := SubmittedFields([]byte(`{"p":`+tc.raw+`}`), []Parameter{p}, 0)
		var reason string
		if err != nil {
			reason = err.Error()
		}
		if reason != tc.reason || err == nil && string(values["p"]) != tc.raw {
			t.Error(tc, reason, values)
		}
	}
	for _, tc := range []struct {
		raw    string
		limit  int
		reason string
	}{
		{"{}", 1, "命令参数超过上限"}, {"xx", 1, "命令参数超过上限"}, {"null", 0, "命令参数必须是对象"}, {"[]", 0, "命令参数必须是对象"}, {"{", 0, "命令参数必须是对象"},
		{"{}", 2, "缺少参数：item"}, {`{"unknown":"x"}`, 0, "缺少参数：item"}, {`{"item":"a","other":true}`, 0, "未知参数：other"},
		{strings.Repeat(" ", 16384) + "{}", 0, "命令参数超过上限"},
	} {
		if _, err := SubmittedFields(json.RawMessage(tc.raw), []Parameter{inner}, tc.limit); err == nil || err.Error() != tc.reason {
			t.Error(tc.limit, len(tc.raw), err)
		}
	}
	p := []Parameter{{Name: "s", Type: "string"}}
	for _, raw := range []string{`{}`, `{"s":" "}`} {
		if _, err := SubmittedFields([]byte(raw), p, 0); err != nil {
			t.Error(raw, err)
		}
	}
	if v, err := SubmittedFields([]byte(`{"s":" ","s":"b"}`), p, -1); err == nil || v != nil || err.Error() != "重复的 JSON 字段：s" {
		t.Error(v, err)
	}
}
