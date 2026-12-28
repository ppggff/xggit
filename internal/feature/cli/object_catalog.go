package cli

import (
	"fmt"
	"slices"
	"strings"
	"xggit/internal/automation"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

// OpenSource holds only the tab position and the facts used during the
// current request. No window, page or selection reaches the Git reader.
type OpenSource struct {
	Index                    int
	Active, HasRepo, HasPage bool
	Location, Page           string
}
type WindowRepository struct {
	Repository
	tab OpenSource
}

func (r WindowRepository) Tab() (int, bool) { return r.tab.Index, r.Opened }

type Repositories []WindowRepository

func CatalogRepositories(store *repocatalog.Store, each func(func(string, OpenSource))) Repositories {
	out := Repositories{}
	if store == nil {
		return out
	}
	c := store.Snapshot()
	names := c.CLINames()
	sessions := map[string]OpenSource{}
	each(func(source string, tab OpenSource) { sessions[source] = tab })
	for id, e := range c.Entries {
		if e.Archived {
			continue
		}
		for sid, src := range e.Sources {
			s, opened := sessions[sid]
			registered := sourceaccess.Location(c, src)
			location := registered
			if opened && s.HasRepo {
				location = s.Location
			}
			locations := slices.Clone(src.WorktreeLocations)
			for _, loc := range []string{location, registered} {
				if !slices.Contains(locations, loc) {
					locations = append(locations, loc)
				}
			}
			out = append(out, WindowRepository{Repository: Repository{ID: id, Name: e.Name, Alias: names[id], Source: sid, Location: location, Kind: src.Kind, Opened: opened, Active: opened && s.Active, Worktrees: locations, Multiple: len(e.Sources) > 1}, tab: s})
		}
	}
	slices.SortFunc(out, func(i, j WindowRepository) int {
		if i.Alias == j.Alias {
			return strings.Compare(i.Source, j.Source)
		}
		return strings.Compare(i.Alias, j.Alias)
	})
	return out
}

func (list Repositories) Resolve(key string) (WindowRepository, error) {
	var found WindowRepository
	count := 0
	for _, r := range list {
		if key != "" && slices.Contains(r.Worktrees, key) {
			r.Location = key
		} else if !(key == "" && r.Active || key != "" && (key == r.ID || key == r.Source || key == r.Alias)) {
			continue
		}
		if r.Active {
			return r, nil
		}
		found = r
		count++
	}
	if count == 1 {
		return found, nil
	}
	if count > 1 {
		return WindowRepository{}, fmt.Errorf("multiple sources; specify sourceId from repo list")
	}
	return WindowRepository{}, fmt.Errorf("no matching repository; run repo list")
}

func DiscussionTarget(uri, instance string, lookup func(string) (WindowRepository, error)) (string, error) {
	_, t, err := automation.DecodeObject(MustObjectRead(uri))
	if err != nil {
		return "", err
	}
	repo, err := lookup(t.Repo)
	if err != nil {
		return "", err
	}
	return DiscussionRef(t, repo.ID, instance)
}
