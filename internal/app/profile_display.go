package app

import (
	"strings"
	"xggit/internal/repocatalog"
)

func catalogSourceDisplay(c repocatalog.Catalog, s repocatalog.Source) string {
	if s.Local != nil {
		return s.Local.Path
	}
	if s.SSH == nil {
		return ""
	}
	return strings.TrimSuffix(c.Connections[s.SSH.ConnectionID].Endpoint(), "/") + s.SSH.Path
}
