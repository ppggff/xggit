package app

import (
	"encoding/json"
	"fmt"
	"xggit/internal/feature/catalog"
)

// Inspect the actual registered preparation before starting its execution.
func (a *App) catalogRequest(id string, fields any) (*readLifecycleIntent, error) {
	raw, err := json.Marshal(fields)
	if err != nil {
		return nil, err
	}
	for _, c := range catalog.Feature().Commands {
		if c.Definition().ID == id {
			prepared, err := c.Prepare(a.catalogHost(), raw)
			if err != nil {
				return nil, err
			}
			return prepared.Intent.(*linkedCommand[catalog.Host, readLifecycleIntent]).value, nil
		}
	}
	return nil, fmt.Errorf("missing catalog command %s", id)
}
func (a *App) sourceRequest(id string, fields any) (*catalogSourceIntent, error) {
	work, err := a.catalogRequest(id, fields)
	if err != nil {
		return nil, err
	}
	return work.catalogSource, nil
}
