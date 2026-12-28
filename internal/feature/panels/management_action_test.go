package panels

import (
	"testing"
	"xggit/internal/collaboration"
)

func TestManagementKeepsTheForegroundOwner(t *testing.T) {
	for _, tc := range []struct {
		section           string
		catalog, settings bool
		want              string
	}{
		{"", true, true, "catalog"}, {"", false, true, "settings"}, {"catalog", false, true, ""}, {"catalog", true, true, "catalog"},
		{"grants", true, false, ""}, {"drafts", true, true, "drafts"}, {"settings", true, true, "settings"}, {"", false, false, ""},
	} {
		if got := (Management{}).Show(tc.section).Destination(tc.catalog, tc.settings); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}

func TestManagementActingOnDraftAndGrantRevisions(t *testing.T) {
	state := collaboration.State{Drafts: map[string]collaboration.Draft{"d": {ID: "d", Space: "repo", Updated: 5}}, Grants: map[string]collaboration.Grant{"g": {Revision: 7}}}
	plan := func(section string, r ManagementEvent) ManagementAction {
		t.Helper()
		v, err := r.Decide(section, section, state, func(collaboration.State) string { return "g" })
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if v := plan("drafts", ManagementEvent{Escape: true, Draft: "d", Section: "catalog"}); v.CloseSource != "internal" || !v.ClearRestore || v.Restore != nil {
		t.Fatal(v)
	}
	if v := plan("", ManagementEvent{}); v.CloseSource != "button" {
		t.Fatal(v)
	}
	if v := plan("drafts", ManagementEvent{Section: "catalog"}); v.Command != "catalog.open" || !v.ClearRestore || v.Target != "" {
		t.Fatal(v)
	}
	if v := plan("catalog", ManagementEvent{Section: "grants"}); v.Command != "settings.open" || !v.ClearRestore || v.Target != "grants" {
		t.Fatal(v)
	}
	if v, err := (ManagementEvent{Draft: "d"}).Decide("drafts", "settings", state, nil); err != nil || v.Restore != nil || v.Command != "" {
		t.Fatal(v, err)
	}
	if v := plan("drafts", ManagementEvent{SelectRepository: true, Repository: "r", Draft: "d"}); v.Request.Target != "r" || v.Request.Kind != "drafts" || !v.ClearRestore {
		t.Fatal(v)
	}
	if v := plan("drafts", ManagementEvent{}); v.Restore != nil || v.Request != nil {
		t.Fatal(v)
	}
	if v := plan("drafts", ManagementEvent{Draft: "d"}); v.Restore.ID != "d" {
		t.Fatal(v)
	}
	if v := plan("drafts", ManagementEvent{Discard: "d", Draft: "unknown"}); v.Command != "collaboration.draft.discard" || v.Request.DraftID != "d" || v.Request.Repository != "repo" || v.Request.ExpectedRevision != 5 {
		t.Fatal(v)
	}
	if _, err := (ManagementEvent{Discard: "missing"}).Decide("drafts", "drafts", state, nil); err == nil {
		t.Fatal("missing draft")
	}
	if v := plan("grants", ManagementEvent{Client: "client"}); v.Request.Kind != "grants" || v.Request.Target != "client" {
		t.Fatal(v)
	}
	if v := plan("grants", ManagementEvent{CreateGrant: "name"}); v.Request.Kind != "create" || v.Request.Title != "name" {
		t.Fatal(v)
	}
	edit := ManagementEvent{ClientAction: "edit", Mode: "some", Scope: "selected", CLIAccess: "read"}
	if v := plan("grants", edit); v.Command != "collaboration.client" || v.Request.Target != "g" || v.Request.ExpectedRevision != 7 || v.Request.Body != "selected" || v.Request.Status != "some" || v.Request.Source != "read" {
		t.Fatal(v)
	}
	if v := plan("grants", ManagementEvent{}); v.Command != "" {
		t.Fatal(v)
	}
	state.Grants["g"] = collaboration.Grant{Revoked: true}
	if _, err := edit.Decide("grants", "grants", state, func(collaboration.State) string { return "g" }); err == nil {
		t.Fatal("revoked grant")
	}
}
