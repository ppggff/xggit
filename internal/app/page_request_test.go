package app

import (
	"fmt"
	"xggit/internal/feature/pages"
)

func (a *App) registeredPageRequest(id, raw string) (*readLifecycleIntent, error) {
	h := openingHost{featureHost{a}, a.current(), a.current().current()}
	for _, command := range pages.Feature().Commands {
		if command.Definition().ID == id {
			prepared, err := command.Prepare(h, []byte(raw))
			if err != nil {
				return nil, err
			}
			return prepared.Intent.(*linkedCommand[pages.Host, readLifecycleIntent]).value, nil
		}
	}
	return nil, fmt.Errorf("unknown page command %s", id)
}
