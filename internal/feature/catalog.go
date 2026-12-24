package feature

import (
	"xggit/internal/cmdkernel"
	"xggit/internal/repocatalog"
)

// CatalogSummary names one version of the repository catalog in receipts, and
// the entry of it that a command is about.
type CatalogSummary struct {
	EntryName          string `json:"entryName,omitempty"`
	EntryGroup         string `json:"entryGroup,omitempty"`
	EntryFavorite      bool   `json:"entryFavorite,omitempty"`
	ExecutionProfileID string `json:"executionProfileId,omitempty"`
	EntryID            string `json:"entryId,omitempty"`
	SourceID           string `json:"sourceId,omitempty"`
	Archived           bool   `json:"archived,omitempty"`
	Key                string `json:"key"`
	Revision           uint64 `json:"revision"`
	ApplicationGit     string `json:"applicationGit"`
	Sort               string `json:"sort"`
}

var CatalogFact = cmdkernel.NewFact[CatalogSummary](150, "catalog")

// DescribeCatalog summarizes the catalog as a whole.
func DescribeCatalog(c repocatalog.Catalog) CatalogSummary {
	return CatalogSummary{Key: cmdkernel.Key(c), Revision: c.Revision, ApplicationGit: c.Executions[repocatalog.LocalDefaultExecution].Git, Sort: c.Sort}
}
