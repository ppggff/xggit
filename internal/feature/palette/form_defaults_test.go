package palette

import (
	"testing"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

func TestPrefillOrdersOverridesAndRetainsOnlyDeclaredValues(t *testing.T) {
	c := FormContext{HasRepository: true, HasPage: true, Repository: "r", Page: "p", Path: "src/a", Revision: "abc", Context: "3", TabWidth: 6, Whitespace: true, Executable: "git2", Server: connectionform.Address{Host: "ssh"}, Draft: historyread.NewDraft().WithKind(gitread.ExpressionKind).WithText("hidden").WithRegexp(true)}
	var args []feature.Parameter
	for _, name := range []string{"page", "query", "kind", "regexp", "context", "executable", "tabWidth", "direction", "host", "panel", "visible", "whitespace"} {
		args = append(args, feature.Parameter{Name: name})
	}
	got := c.Prefill(args, func(v map[string]string) {
		if v["query"] != "" || v["regexp"] != "false" || v["page"] != "p" || v["repository"] != "r" || v["revision"] != "abc" || v["host"] != "" {
			t.Fatal(v)
		}
		v["kind"] = "作者"
	}, func(v map[string]string) {
		if v["host"] != "ssh" || v["direction"] != "all" || v["context"] != "3" {
			t.Fatal(v)
		}
		v["direction"] = "next"
	}, func(v map[string]string) {
		if v["kind"] != "author" {
			t.Fatal(v)
		}
		v["panel"] = "files"
	})
	if len(got) != len(args) || got["panel"] != "files" || got["direction"] != "next" || got["whitespace"] != "true" || got["tabWidth"] != "6" || got["executable"] != "git2" {
		t.Fatal(got)
	}
	if got := (FormContext{}).Prefill([]feature.Parameter{{Name: "page"}, {Name: "context"}}, nil, nil, nil); len(got) != 0 {
		t.Fatal(got)
	}
	if got := FormValues(args, map[string]string{"kind": "作者"}, true, nil); got["kind"] != "作者" {
		t.Fatal(got)
	}
	if got := FormValues(args, map[string]string{"kind": "文件路径"}, false, nil); got["kind"] != "文件路径" {
		t.Fatal(got)
	}
	v := map[string]string{"projectionToken": "token"}
	LibraryDefaults(v, Library{}, false)
	if v["projectionToken"] != "token" {
		t.Fatal(v)
	}
	LibraryDefaults(v, Library{}, true)
	if v["projectionToken"] != "" {
		t.Fatal(v)
	}
}
func TestFormVisibilityDoesNotConsultUnrelatedOwners(t *testing.T) {
	var show Visibility
	if !show.Shows("field", nil, nil) || When(FormField).Shows("projectionToken", nil, nil) || !KeepEmpty("name") {
		t.Fatal("unconditional field")
	}
	show = When(ByMode(func(mode, key string) bool { return mode == "only" && key == "name" }))
	if !show.Shows("name", map[string]string{"mode": "only"}, nil) || show.Shows("name", nil, nil) {
		t.Fatal("mode not applied")
	}

}

// New built-in forms can share field names with unrelated page or editor
// settings. A draft and a user's explicit choice have separate lifetimes.
func TestPrefillValidatesNormalizedChoicesWithoutReplacingCommandSeeds(t *testing.T) {
	c := FormContext{HasPage: true}
	params := []feature.Parameter{
		{Name: "kind", Enum: []string{"author"}, Required: true},
		{Name: "direction", Enum: []string{"next", "previous"}, Required: true},
		{Name: "panel", Enum: []string{"commands", "settings"}},
		{Name: "tree", Enum: []string{"sidebar", "files"}},
		{Name: "context", Enum: []string{"one", "two"}},
	}
	got := c.Prefill(params, func(v map[string]string) {
		v["panel"] = "commands"
		v["tree"] = ""
		v["kind"] = "作者"
	}, func(v map[string]string) { v["context"] = "other" }, func(v map[string]string) {
		if v["kind"] != "author" || v["context"] != "other" {
			t.Fatal(v)
		}
		v["context"] = "two"
	})
	if len(got) != 4 || got["kind"] != "author" || got["panel"] != "commands" || got["tree"] != "" || got["context"] != "two" {
		t.Fatal("command, normalized or deliberately empty value lost", got)
	}
	if _, ok := got["direction"]; ok {
		t.Fatal("required choice silently selected", got)
	}
	got = c.Prefill(params, nil, nil, func(v map[string]string) { v["context"] = "other" })
	if _, ok := got["context"]; ok || got["tree"] != "sidebar" {
		t.Fatal("invalid final choice or valid common fallback", got)
	}
}

func TestFormRoleRequiresAnExplicitProvider(t *testing.T) {
	p := feature.Parameter{Name: "page", Title: "Page", Type: "string", Required: true}
	if show, submit, required := fieldRole(p, nil, false); !show || !submit || !required {
		t.Fatal("display callback hid a mandatory input")
	}
	p.Provided = true
	if show, submit, required := fieldRole(p, nil, false); show || !submit || !required {
		t.Fatal("host address was lost")
	}
	p.Provided, p.Required = false, false
	if show, submit, required := fieldRole(p, nil, false); show || submit || required {
		t.Fatal("unrelated value leaked")
	}
}
