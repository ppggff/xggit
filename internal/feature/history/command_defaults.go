package history

import (
	"encoding/json"
	"strconv"
	"xggit/internal/gitread"
	"xggit/internal/historyorder"
	"xggit/internal/historyread"
)

// An action on a visible row uses that commit, even while a detail for an
// earlier row is still mounted.
func TargetDefault(s State, fallback string) string {
	if row := s.Row(); row >= 0 && row < s.Visible() {
		return s.VisibleID(row)
	}
	return fallback
}
func ScopeDefaults(v map[string]string, branch string, refs []gitread.Ref) {
	v["mode"] = "only"
	for _, r := range refs {
		if r.Name == "refs/heads/"+branch && r.IsCommit() {
			v["target"] = r.Name
		}
	}
}
func OrderDefault(s State) string {
	if choice, ok := historyorder.Lookup(s.Criteria().Order); ok {
		return choice.Value
	}
	return historyorder.Default
}

func FileDefaults(v map[string]string, onlyFile, follow bool) {
	v["onlyFile"], v["follow"] = strconv.FormatBool(onlyFile), strconv.FormatBool(follow)
}

func SelectionDefaults(v map[string]string, commit string, current func() (string, string)) {
	v["mode"], v["commits"] = "replace", "[]"
	if current == nil {
		return
	}
	v["projectionToken"], v["selectionToken"] = current()
	if historyread.FixedRevision(commit) {
		data, _ := json.Marshal([]string{commit})
		v["commits"] = string(data)
	}
}
func FoldDefaults(v map[string]string, history bool, token func() string) {
	v["mode"], v["target"] = "collapse-all", ""
	if history {
		v["projectionToken"] = token()
	}
}
