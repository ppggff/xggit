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

// ForTarget keeps unrelated address fields out of both the visible form
// and the submitted arguments. The draft keeps them for a later scope edit.
func (v Visibility) ForTarget(policy feature.TargetPolicy) Visibility {
	if policy.WhenPage == nil {
		return v
	}
	return func(field string, values map[string]string, owner func() pagekind.List) bool {
		if field == "page" || field == "repository" {
			return policy.WhenPage(values["panel"], values["scope"], values["kind"])
		}
		return v.Shows(field, values, owner)
	}
}

// A required argument always has a provider. The host submits a bound
// address without displaying it. Optional controls may be presentation-only
// choices, but a required user value cannot disappear behind a display rule.
// Only the operation's own condition can retire that argument.
func fieldRole(p feature.Parameter, values map[string]string, visible bool) (show, submit, required bool) {
	active, required := p.DraftRole(values)
	submit = active && (required || p.Provided || visible)
	return submit && !p.Provided, submit, required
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
			if p.Name == "kind" && !user && !p.Independent {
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
