package catalog

import (
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

// LocationConfig borrows the applied profiles for a single synchronous
// selection. It never acquires a connection or keeps the profile map.
type LocationConfig struct {
	Application gitread.Executor
	Profiles    map[string]gitread.SSHConfig
}

// Independent never inherits another task's credentials or transient program.
// An invalid managed profile is an error on this path.
func (e *Engine) Independent(c LocationConfig, location string, lookup func(string) (repocatalog.Reference, bool)) (gitread.Executor, error) {
	if ref, ok := lookup(location); ok {
		return sourceaccess.Executor(e.Snapshot(), ref, c.Application)
	}
	selected, err := c.endpoint(location, nil)
	if err != nil {
		return gitread.Executor{}, err
	}
	return selected, nil
}

// ForTask consults the catalog once. Only a continuation of the same source
// can use the binding selected before the applied profiles changed.
func (e *Engine) ForTask(c LocationConfig, location string, parent *gitread.Executor, source string, lookup func(string) (repocatalog.Reference, bool)) gitread.Executor {
	if location == "" {
		if parent != nil {
			return *parent
		}
		return c.Application
	}
	if ref, ok := lookup(location); ok {
		if selected, err := sourceaccess.Executor(e.Snapshot(), ref, c.Application); err == nil {
			if parent != nil && source != "" && source == ref.SourceID {
				return *parent
			}
			return selected
		}
	}
	// A task without a usable catalog selection keeps the legacy endpoint fallback.
	selected, _ := c.endpoint(location, parent)
	return selected
}

func (c LocationConfig) endpoint(location string, parent *gitread.Executor) (gitread.Executor, error) {
	selected := c.Application
	if parent != nil {
		selected = *parent
	}
	selected.SSH = gitread.SSHConfig{}
	endpoint, _, err := gitread.ParseLocation(location)
	if err == nil && endpoint.Host != "" {
		if parent != nil && parent.SSH.Host != "" && parent.SSH.ID() == endpoint.ID() {
			endpoint = parent.SSH
		} else if profile, ok := c.Profiles[endpoint.ID()]; ok {
			endpoint = profile
		}
		selected.SSH = endpoint
	}
	return selected, err
}
