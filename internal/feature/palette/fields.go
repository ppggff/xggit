package palette

import (
	"xggit/internal/feature"
	"xggit/internal/pagekind"
	"xggit/internal/searchterm"
)

// Visibility and normalization operate on the same draft for display and
// submission. Only contextual rules need to inspect the actual form owner.
type Visibility func(field string, values map[string]string, owner func() pagekind.List) bool

func (v Visibility) Shows(field string, values map[string]string, owner func() pagekind.List) bool {
	return v == nil || v(field, values, owner)
}
func When(test func(string, map[string]string) bool) Visibility {
	return func(field string, values map[string]string, _ func() pagekind.List) bool { return test(field, values) }
}
func ByMode(test func(mode, field string) bool) func(string, map[string]string) bool {
	return func(field string, values map[string]string) bool { return test(values["mode"], field) }
}
func FormField(field string, _ map[string]string) bool { return field != "projectionToken" }
func KeepEmpty(string) bool                            { return true }

// FormValues projects only declared parameters. A user command may name its
// own field "kind" and must keep the exact input, including localized text.
func FormValues(parameters []feature.Parameter, values map[string]string, user bool, normalize func(map[string]string)) map[string]string {
	out := map[string]string{}
	for _, p := range parameters {
		if value, ok := values[p.Name]; ok {
			if p.Name == "kind" && !user {
				for _, id := range []string{"commit", "message", "author", "committer", "pickaxe", "ref", "code"} {
					if value == searchterm.Kind(id) {
						value = id
						break
					}
				}
			}
			out[p.Name] = value
		}
	}
	if normalize != nil {
		normalize(out)
	}
	return out
}

func NoPage(string, string, string) bool       { return false }
func PageRequired(string, string, string) bool { return true }
func PageScope(_, scope, _ string) bool        { return scope == "page" }
