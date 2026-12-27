package catalog

import (
	"errors"
	"testing"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
)

type catalogSessionProbe struct {
	*fakeHost
	changes sessionChanges
}
type sessionChanges struct {
	Sessions
	save     *Saving
	open     bool
	activate EntryRequest
	rebind   *Rebinding
	blocked  error
	archive  *Archiving
}

func (p *catalogSessionProbe) Sessions() Sessions { return &p.changes }
func (c *sessionChanges) SaveCatalogEntry(v *Saving, open bool) (feature.Intent[Host], error) {
	c.save, c.open = v, open
	return nil, nil
}
func (c *sessionChanges) ActivateCatalogEntry(r EntryRequest) (feature.Intent[Host], error) {
	c.activate = r
	return nil, nil
}
func (c *sessionChanges) CanRebind() error { return c.blocked }
func (c *sessionChanges) RebindCatalogSource(v *Rebinding) (feature.Intent[Host], error) {
	c.rebind = v
	return nil, nil
}
func (c *sessionChanges) Archive(v *Archiving) (feature.Intent[Host], error) {
	c.archive = v
	return nil, nil
}

func TestCatalogSessionRequests(t *testing.T) {
	h := &catalogSessionProbe{fakeHost: newHost(t)}
	commands := featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
	prepare := func(id, raw string) sessionChanges {
		t.Helper()
		h.changes = sessionChanges{}
		if _, err := commands.Prepare(id, raw); err != nil {
			t.Fatal(id, err)
		}
		return h.changes
	}
	for i, raw := range []string{`{"path":"/new","kind":"local-git","open":true}`, `{"path":"/new","kind":"local-git","open":false}`, `{"path":"/new","kind":"local-git"}`} {
		change := prepare(AddCommand, raw)
		if change.save == nil || change.save.Command() != AddCommand || change.open != (i == 0) || change.save.fields.Path == nil || *change.save.fields.Path != "/new" {
			t.Error(i, change)
		}
	}
	edited := prepare(EditCommand, `{"repository":"alpha","group":"","favorite":false}`)
	if edited.open || edited.save == nil || edited.save.Command() != EditCommand || edited.save.fields.Group == nil || *edited.save.fields.Group != "" || edited.save.fields.Name != nil || edited.save.fields.Favorite == nil || *edited.save.fields.Favorite {
		t.Error(edited)
	}
	activated := prepare(ActivateCommand, `{"repository":"beta","projectionToken":"check"}`)
	if activated.activate != (EntryRequest{Repository: "beta", ProjectionToken: "check"}) {
		t.Error(activated)
	}
	configured := prepare(ConfigureSourceCommand, `{"repository":"alpha","git":""}`)
	if configured.rebind == nil || configured.rebind.Command() != ConfigureSourceCommand || configured.rebind.fields.Git == nil || *configured.rebind.fields.Git != "" || configured.rebind.fields.Path != nil {
		t.Error(configured)
	}
	choice := prepare(SelectSourceCommand, `{"repository":"alpha","target":"a-other"}`)
	if choice.rebind == nil || choice.rebind.Reference().SourceID != "a-other" {
		t.Error(choice)
	}
	for _, tc := range []struct{ id, repository string }{{CloseCommand, "alpha"}, {RemoveCommand, "alpha"}, {RestoreCommand, "old"}} {
		change := prepare(tc.id, `{"repository":"`+tc.repository+`"}`)
		if change.archive == nil || change.archive.Command() != tc.id {
			t.Error(tc, change)
		}
	}
	for _, id := range []string{AddCommand, EditCommand, ConfigureSourceCommand, SelectSourceCommand, CloseCommand, RemoveCommand, RestoreCommand} {
		h.changes = sessionChanges{}
		if _, err := commands.Prepare(id, `{"projectionToken":"stale"}`); err == nil || h.changes != (sessionChanges{}) {
			t.Error("accepted a stale window", id, err)
		}
	}
	for _, id := range []string{ConfigureSourceCommand, SelectSourceCommand} {
		block := errors.New("cannot change the source")
		h.changes = sessionChanges{blocked: block}
		if _, err := commands.Prepare(id, `{}`); !errors.Is(err, block) || h.changes.rebind != nil {
			t.Error("changed an unavailable session", id, err)
		}
	}
}
