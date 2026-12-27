package catalog

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
)

const availableCatalogClosure feature.AvailabilityID = "catalog-closure"

// Sessions is the part of catalog management that needs to coordinate open
// repositories, owned inputs and running work in the application.
type Sessions interface {
	CloseOthers(*cmdexec.Execution)
	Archive(*Archiving) (feature.Intent[Host], error)
	SaveCatalogEntry(*Saving, bool) (feature.Intent[Host], error)
	ActivateCatalogEntry(EntryRequest) (feature.Intent[Host], error)
	CanRebind() error
	RebindCatalogSource(*Rebinding) (feature.Intent[Host], error)
}
type EntryRequest struct {
	ProjectionToken string `json:"projectionToken,omitempty"`
	Repository      string `json:"repository,omitempty"`
}

func closeRepository(h Host, r EntryRequest) (feature.Intent[Host], error) {
	return archive(h, CloseCommand, r)
}
func removeRepository(h Host, r EntryRequest) (feature.Intent[Host], error) {
	return archive(h, RemoveCommand, r)
}
func restoreRepository(h Host, r EntryRequest) (feature.Intent[Host], error) {
	return archive(h, RestoreCommand, r)
}
func archive(h Host, command string, r EntryRequest) (feature.Intent[Host], error) {
	change, err := PrepareArchiving(h, command, r.Repository, r.ProjectionToken)
	if err != nil {
		return nil, err
	}
	return h.Sessions().Archive(change)
}

const availableCatalogEdit feature.AvailabilityID = "catalog-edit"

// Addition keeps omitted fields distinct from explicitly clearing them. The
// decoder owns each pointer, including favorite, for the lifetime of this request.
type Addition struct {
	Fields
	Open            *bool  `json:"open,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

type editRequest struct {
	EntryRequest
	Name      *string `json:"name,omitempty"`
	Group     *string `json:"group,omitempty"`
	Favorite  *bool   `json:"favorite,omitempty"`
	Git       *string `json:"git,omitempty"`
	Python    *string `json:"python,omitempty"`
	Target    *string `json:"target,omitempty"`
	Direction string  `json:"direction,omitempty"`
}

type sourceRequest struct {
	EntryRequest
	Target string `json:"target,omitempty"`
}

func addRepository(h Host, r Addition) (feature.Intent[Host], error) {
	change, err := PrepareAdding(h, r.Fields, r.ProjectionToken)
	if err != nil {
		return nil, err
	}
	return h.Sessions().SaveCatalogEntry(change, r.Open != nil && *r.Open)
}
func editRepository(h Host, r editRequest) (feature.Intent[Host], error) {
	change, err := PrepareProperties(h, Properties{Repository: r.Repository, Fields: Fields{Name: r.Name, Group: r.Group, Favorite: r.Favorite, Git: r.Git, Python: r.Python}, Alias: r.Target, Direction: r.Direction, Token: r.ProjectionToken})
	if err != nil {
		return nil, err
	}
	return h.Sessions().SaveCatalogEntry(change, false)
}
func activateRepository(h Host, r EntryRequest) (feature.Intent[Host], error) {
	return h.Sessions().ActivateCatalogEntry(r)
}
func changeSourceSettings(h Host, r EditDraft) (feature.Intent[Host], error) {
	if err := h.Sessions().CanRebind(); err != nil {
		return nil, err
	}
	change, err := PrepareConfigured(h, r.Repository, r.Fields, r.ProjectionToken)
	if err != nil {
		return nil, err
	}
	return h.Sessions().RebindCatalogSource(change)
}
func selectSource(h Host, r sourceRequest) (feature.Intent[Host], error) {
	if err := h.Sessions().CanRebind(); err != nil {
		return nil, err
	}
	change, err := PrepareSelected(h, r.Repository, r.Target, r.ProjectionToken)
	if err != nil {
		return nil, err
	}
	return h.Sessions().RebindCatalogSource(change)
}
