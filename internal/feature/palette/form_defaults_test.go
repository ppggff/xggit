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
	if NoPage("", "", "") || !PageRequired("", "", "") || !PageScope("", "page", "") || PageScope("", "panel", "") {
		t.Fatal("context")
	}
}
