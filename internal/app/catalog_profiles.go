package app

// Cross-feature coordination. Share the profile store and verification slot between the
// catalog and connection editor.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/catalog"
	"xggit/internal/feature/connections"
	"xggit/internal/repocatalog"
)

// sharedProfiles gives the connections the catalog that keeps their profiles and
// the window that edits them.
type sharedProfiles struct{ a *App }

func (s sharedProfiles) Store() *repocatalog.Store { return s.a.catalog.Store() }
func (s sharedProfiles) Unavailable() string       { return s.a.catalogChangeDisabled() }
func (s sharedProfiles) Slot() *cmdexec.Slot       { return s.a.catalog.Slot() }
func (s sharedProfiles) Token() string             { return s.a.catalogToken() }
func (s sharedProfiles) Verifying(fromWindow bool) { s.a.catalog.Verifying(fromWindow) }

func (s sharedProfiles) Editing(kind, target string) connections.Editing {
	return connections.Editing{Open: s.a.catalog.State.Shown().Open, Shown: s.a.catalog.ShowsProfile(kind, target), Key: s.a.catalog.EditingKey(kind, target)}
}

func (s sharedProfiles) SyncGit(executable string) (before, after repocatalog.Catalog, err error) {
	before, after, err = s.a.catalog.SyncGit(executable)
	if err != nil {
		s.a.catalogFailure(err)
	} else if before.Revision != after.Revision {
		s.a.catalogRecovered()
	}
	return before, after, err
}

func (s sharedProfiles) Settle(v connections.Settlement) ([]cmdkernel.Effect, func()) {
	effects, install := s.a.catalog.Settle(catalog.Settlement{Kind: v.Kind, Target: v.Target, Saved: v.Saved, Owned: v.Owned})
	return effects, func() {
		install()
		s.a.invalidateNavigator()
	}
}

// catalogChangeDisabled is why nothing may change the catalog now, or "".
func (a *App) catalogChangeDisabled() string { return catalog.Unavailable(a.catalogHost()) }
