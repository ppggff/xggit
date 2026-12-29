package history

import (
	"encoding/json"
	"sort"
	"strings"
	"xggit/internal/pagekind"

	"xggit/internal/gitread"
	"xggit/internal/refname"
)

// DynamicReferences keeps named references. A file history follows its file
// even when its starting point is a branch.
func (s State) DynamicReferences(file bool) bool {
	return !file && (Range{mode: s.referenceMode}).Dynamic()
}

// Condition keys are the removal targets shared by the menu and commands.
type Condition struct{ Key, Label string }

// AppliedConditions describes the visible query, never the pending edit.
func (s State) AppliedConditions(file bool, t func(string) string) []Condition {
	var out []Condition
	if s.DynamicReferences(file) {
		var refs []string
		for name := range s.included {
			refs = append(refs, name)
		}
		sort.Strings(refs)
		for _, name := range refs {
			out = append(out, Condition{"include:" + name, t("显示：") + refname.Label(name)})
		}
		refs = nil
		for name := range s.hidden {
			refs = append(refs, name)
		}
		sort.Strings(refs)
		for _, name := range refs {
			out = append(out, Condition{"hide:" + name, t("隐藏：") + refname.Label(name)})
		}
	}
	if s.query.Text != "" {
		label := t(gitread.SearchKindLabel(s.query.Kind)) + t("：") + s.SearchLabel()
		if s.query.Regexp {
			label = t("正则 · ") + label
		}
		out = append(out, Condition{"text", label})
	}
	if s.query.Path != "" && !file {
		out = append(out, Condition{"path", t("路径：") + s.query.Path})
	}
	if s.query.Since != "" {
		out = append(out, Condition{"since", t("起始：") + s.query.Since})
	}
	if s.query.Until != "" {
		out = append(out, Condition{"until", t("结束：") + s.query.Until})
	}
	for _, filter := range s.query.Filters {
		data, _ := json.Marshal(filter)
		out = append(out, Condition{"filter:" + string(data), filter.Label(t)})
	}
	return out
}

// WithoutConditions returns the query to read next. The applied one
// keeps describing the displayed list until that read succeeds.
func WithoutConditions(q gitread.Query, file bool, keys ...string) gitread.Query {
	q = q.Clone()
	for _, key := range keys {
		switch key {
		case "all":
			q.Text, q.Since, q.Until, q.Filters = "", "", "", nil
			if !file {
				q.Path = ""
			}
		case "text":
			q.Text = ""
		case "path":
			q.Path = ""
		case "since":
			q.Since = ""
		case "until":
			q.Until = ""
		default:
			var f gitread.HistoryFilter
			if value, ok := strings.CutPrefix(key, "filter:"); ok && json.Unmarshal([]byte(value), &f) == nil {
				q.Filters = WithoutFilter(q.Filters, f)
			}
		}
	}
	return q
}
func (condition Condition) Reference() string {
	for _, prefix := range []string{"include:", "hide:"} {
		if strings.HasPrefix(condition.Key, prefix) {
			return strings.TrimPrefix(condition.Key, prefix)
		}
	}
	return ""
}

// Group reference verbs once; the menu retains a label for each removable condition.
func SummarizeConditions(conditions []Condition, t func(string) string) string {
	var included, hidden, other []string
	for _, condition := range conditions {
		switch {
		case strings.HasPrefix(condition.Key, "include:"):
			included = append(included, refname.Label(strings.TrimPrefix(condition.Key, "include:")))
		case strings.HasPrefix(condition.Key, "hide:"):
			hidden = append(hidden, refname.Label(strings.TrimPrefix(condition.Key, "hide:")))
		default:
			other = append(other, condition.Label)
		}
	}
	var groups []string
	if len(included) > 0 {
		groups = append(groups, t("引用：")+strings.Join(included, t("、")))
	}
	if len(hidden) > 0 {
		groups = append(groups, t("隐藏：")+strings.Join(hidden, t("、")))
	}
	return strings.Join(append(groups, other...), " · ")
}

func (s State) PageReferences(kind pagekind.Kind) bool {
	return s.DynamicReferences(kind == pagekind.File)
}

func (s State) PageFilters(kind pagekind.Kind, text func(string) string) []Condition {
	return s.AppliedConditions(kind == pagekind.File, text)
}
func (s State) conditionKeys(kind pagekind.Kind, text func(string) string) []string {
	var keys []string
	for _, c := range s.PageFilters(kind, text) {
		keys = append(keys, c.Key)
	}
	return keys
}
func (s State) ValidateConfiguration(id, target string, kind pagekind.Kind, restoring bool, text func(string) string) error {
	if id != "history.order" && id != "history.condition.remove" {
		return nil
	}
	c := Conditions{History: kind.Traits().List == pagekind.Commits, Restoring: restoring}
	var keys []string
	if id == "history.condition.remove" && target != "all" && c.History && !c.Restoring {
		keys = s.conditionKeys(kind, text)
	}
	return c.CheckConfiguration(id, target, keys)
}
