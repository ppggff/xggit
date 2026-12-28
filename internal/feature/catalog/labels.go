package catalog

import (
	"path/filepath"
	"strings"
	"xggit/internal/gitread"
)

// DisplayName resolves the visible name without changing the Git identity.
func DisplayName(repo *gitread.Repo, alias string, unavailable bool) string {
	if alias != "" {
		return alias
	}
	if unavailable {
		name := filepath.Base(repo.Path)
		if repo.Endpoint.Host != "" {
			name += " · " + repo.Endpoint.Host
		}
		return name
	}
	return DiscoveredName(repo)
}

// DiscoveredName is the default label for a resolved source.
func DiscoveredName(repo *gitread.Repo) string {
	name := filepath.Base(repo.Common)
	if name == ".git" {
		name = filepath.Base(filepath.Dir(repo.Common))
	}
	if repo.Endpoint.Host != "" {
		name += " · " + repo.Endpoint.Host
	}
	return name
}

// Labels are projections of the open roster, never repository identifiers.
func Labels[K comparable](count int, at func(int) K, source func(K) (*gitread.Repo, string, bool)) map[K]string {
	labels := make(map[K]string, count)
	groups := map[string][]K{}
	for i := range count {
		s := at(i)
		repo, alias, unavailable := source(s)
		if repo == nil {
			continue
		}
		name := DisplayName(repo, alias, unavailable)
		labels[s] = name
		if count > 1 {
			groups[name] = append(groups[name], s)
		}
	}
	for name, group := range groups {
		if len(group) < 2 {
			continue
		}
		for depth := 1; ; depth++ {
			seen := map[string]bool{}
			unique, complete := true, true
			for _, s := range group {
				repo, _, _ := source(s)
				parent := filepath.Dir(repo.Path)
				parts := strings.Split(filepath.ToSlash(parent), "/")
				if len(parts) > depth {
					parts = parts[len(parts)-depth:]
					complete = false
				}
				suffix := strings.Join(parts, "/")
				if repo.Endpoint.Host != "" {
					suffix = repo.Endpoint.Location(suffix)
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
