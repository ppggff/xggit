package undo

import (
	"reflect"
	"testing"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
)

type rule struct{ k, origin string }

func (r rule) Kind() string                    { return r.k }
func (r rule) Origin() string                  { return r.origin }
func (r rule) Matches(e cmdkernel.Effect) bool { return e.Kind == r.origin }

func TestCatalogRefusesAmbiguityAndOwnsPolicyLists(t *testing.T) {
	rules := []rule{{"edit", "updated"}, {"erase", "removed"}}
	p := feature.UndoPolicy{ID: "change", Kinds: []string{"edit", "erase"}, Condition: "on commit"}
	bad := []feature.UndoPolicy{{ID: "", Kinds: p.Kinds, Condition: "x"}, {ID: "none", Kinds: p.Kinds, Condition: "x"}, {ID: "p", Kinds: p.Kinds}, {ID: "p", Condition: "x"}, {ID: "p", Kinds: []string{"missing"}, Condition: "x"}, {ID: "p", Kinds: []string{"edit", "edit"}, Condition: "x"}}
	for _, policy := range append(bad, p) {
		if _, err := Register(rules, []feature.UndoPolicy{p, policy}); err == nil {
			t.Fatal("accepted policy", policy)
		}
	}
	for _, v := range []rule{{"", "x"}, {"a", ""}, {"edit", "other"}} {
		if _, err := Register(append(rules, v), nil); err == nil {
			t.Fatal("accepted rule", v)
		}
	}
	table, err := Register(rules, []feature.UndoPolicy{p})
	if err != nil {
		t.Fatal(err)
	}
	p.Kinds[0] = "x"
	rules[0].k = "x"
	if _, ok := table.Lookup("x"); ok || table.HasPolicy("x") {
		t.Fatal("unregistered kind")
	}
	if v, ok := table.Lookup("edit"); !ok || v.Kind() != "edit" || v.Origin() != "updated" {
		t.Fatal(v)
	}
	for range 2 {
		got, ok := table.Policy("change")
		if !ok || !table.HasPolicy("change") || got.ID != "change" || got.Condition != "on commit" || !reflect.DeepEqual(got.Kinds, []string{"edit", "erase"}) {
			t.Fatal(got)
		}
		got.Kinds[0] = "corrupt"
	}
}

type probe struct {
	featuretest.Host
	asked, prepared []bool
	request         Request
}

func (h *probe) Blocked(redo bool) string { h.asked = append(h.asked, redo); return "blocked" }
func (h *probe) Replay(redo bool, v Request) (feature.Intent[Host], error) {
	h.prepared = append(h.prepared, redo)
	h.request = v
	return nil, nil
}
func TestUndoAndRedoContracts(t *testing.T) {
	f := Feature()
	if f.Name != "undo" || len(f.States) != 1 || f.States[0].ID != "undo" || len(f.Commands) != 2 || len(f.Rules) != 2 || ReplayCommand("other") {
		t.Fatal("incomplete registration")
	}
	for i, id := range []string{"history.undo", "history.redo"} {
		h := &probe{}
		cmd, rule := f.Commands[i], f.Rules[i]
		d := cmd.Definition()
		if d.ID != id || !ReplayCommand(id) || !d.FrontOnly || !d.Async || !d.ApplicationControl || d.Needs != feature.NeedsRepository || d.Admission != feature.AdmitForeground || d.State != "undo" || d.Result != feature.ResultUndo || d.Availability != rule.ID || !rule.Windowless || rule.Unavailable(h, feature.Question{}) != "blocked" || !reflect.DeepEqual(h.asked, []bool{i == 1}) {
			t.Fatal(d, h.asked)
		}
		if _, err := cmd.Prepare(h, []byte(`{"repository":"elsewhere"}`)); err == nil || len(h.prepared) != 0 {
			t.Fatal("accepted hidden target")
		}
		raw := []byte(`{"projectionToken":"freeze"}`)
		if _, err := cmd.Prepare(h, raw); err != nil || !reflect.DeepEqual(h.prepared, []bool{i == 1}) || h.request.ProjectionToken != "freeze" || Projection(raw) != "freeze" || Projection(nil) != "" {
			t.Fatal(err, h)
		}
	}
}

func TestCommandPolicyReportsOnlyRegisteredInverses(t *testing.T) {
	r, err := Register([]rule{{"edit", "changed"}}, []feature.UndoPolicy{{ID: "can-edit", Kinds: []string{"edit"}, Condition: "committed"}})
	if err != nil {
		t.Fatal(err)
	}
	if !r.AcceptsCommand("none") || r.CommandPolicy("none").Mode != "none" || r.AcceptsCommand("missing") || r.CommandPolicy("missing").Mode != "" {
		t.Fatal("unknown and explicitly absent policies must differ")
	}
	got := r.CommandPolicy("can-edit")
	if !r.AcceptsCommand("can-edit") || got.Mode != "state" || got.Condition != "committed" || !reflect.DeepEqual(got.Kinds, []string{"edit"}) {
		t.Fatal(got)
	}
	got.Kinds[0] = "x"
	if r.CommandPolicy("can-edit").Kinds[0] != "edit" {
		t.Fatal("lent the registry's list")
	}
}
