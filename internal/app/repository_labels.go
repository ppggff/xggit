package app

// Cross-feature coordination. Disambiguate open repository labels using the current workspace
// order.

import (
	"path/filepath"
	"strings"
	"xggit/internal/workspacenav"
)

// Labels are projections of the open roster, never repository identifiers.
func repositoryLabels(sessions workspacenav.Tabs[*session]) map[*session]string {
	labels := make(map[*session]string, sessions.Len())
	groups := map[string][]*session{}
	for _, s := range sessions.All() {
		if s == nil || s.repo == nil {
			continue
		}
		name := repoName(s)
		labels[s] = name
		groups[name] = append(groups[name], s)
	}
	for name, group := range groups {
		if len(group) < 2 {
			continue
		}
		for depth := 1; ; depth++ {
			seen := map[string]bool{}
			unique, complete := true, true
			for _, s := range group {
				parent := filepath.Dir(s.repo.Path)
				parts := strings.Split(filepath.ToSlash(parent), "/")
				if len(parts) > depth {
					parts = parts[len(parts)-depth:]
					complete = false
				}
				suffix := strings.Join(parts, "/")
				if s.repo.Endpoint.Host != "" {
					suffix = s.repo.Endpoint.Location(suffix)
				}
				label := name + " · " + suffix
				if seen[label] {
					unique = false
				}
				seen[label], labels[s] = true, label
			}
			if unique || complete {
				break
			}
		}
	}
	return labels
}
