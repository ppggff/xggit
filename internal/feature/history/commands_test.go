package history

import (
	"encoding/json"
	"fmt"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
)

type testHost struct {
	featuretest.Host
	view    Conditions
	state   State
	plan    Plan
	choice  *Choice
	spacing int
}

func (h *testHost) Conditions() Conditions { return h.view }
func (h *testHost) SelectionPage(SelectRequest) (Projection, map[string]bool, error) {
	return projection(h.state), nil, nil
}
func (h *testHost) InstallSelection(v *Choice) (feature.Intent[Host], error) {
	h.choice = v
	return &testIntent{}, nil
}
func (h *testHost) Coordinate(v Plan) (feature.Intent[Host], error) {
	h.plan = v
	return &testIntent{}, nil
}
func (h *testHost) LaneSpacing() int { return h.spacing }
func (h *testHost) SetSpacing(e *cmdexec.Execution, v Spacing) error {
	b, z := v.Targets()
	return h.Answer(e).Commit([]cmdkernel.Effect{{Kind: SpacingSaved, Before: b, After: z}}, func() { h.spacing = v.After() })
}

type testIntent struct{}

func (*testIntent) Start(Host) (feature.Start, error)    { return feature.Start{}, nil }
func (*testIntent) Apply(Host, *cmdexec.Execution) error { return nil }

func TestCommandsPrepareTypedPlansAndRejectInvalidFields(t *testing.T) {
	h := &testHost{state: linear(), spacing: 22}
	f := Feature()
	c := featuretest.Commands[Host]{Host: h, Base: &h.Host, Feature: f}
	if len(f.Commands) != 20 || len(f.Parts) != 3 || len(f.Rules) != 4 {
		t.Fatal("incomplete registration")
	}
	for _, request := range []struct{ id, raw string }{
		{"history.fold", `{"mode":"expand-all"}`}, {"history.columns", `{"reset":true}`}, {"history.latest", `{}`}, {"history.locate", `{"target":"HEAD"}`},
		{"history.search", `{"query":"first","kind":"message"}`}, {"history.background", `{"mode":"pause"}`}, {"history.find", `{"mode":"cancel"}`},
		{"history.filter.add", `{"path":"dir"}`}, {"history.filters.clear", `{}`}, {"history.scope", `{"mode":"hide","target":"refs/heads/gone","enabled":false}`},
		{"history.order", `{"sort":"date"}`}, {"history.load", `{"mode":"all"}`}, {"history.condition.remove", `{"target":"all"}`}, {"history.main", `{}`},
		{"search.navigate", `{"direction":"next"}`}, {"file.history.configure", `{"follow":false,"onlyFile":true}`}, {"history.related.open", `{"target":"refs/heads/main"}`}, {"identity.search", `{"kind":"author","name":"A"}`},
	} {
		v, err := c.Prepare(request.id, request.raw)
		if err != nil || v == nil || h.plan.Command != request.id {
			t.Fatal(request, err, h.plan.Command)
		}
		switch request.id {
		case "history.search":
			if h.plan.Query == nil || *h.plan.Query != "first" || h.plan.Kind != "message" {
				t.Fatal(h.plan)
			}
		case "history.scope":
			if h.plan.Enabled == nil || *h.plan.Enabled || h.plan.Target != "refs/heads/gone" {
				t.Fatal(h.plan)
			}
		case "file.history.configure":
			if h.plan.Follow == nil || *h.plan.Follow || h.plan.OnlyFile == nil || !*h.plan.OnlyFile {
				t.Fatal(h.plan)
			}
		}
	}
	if _, err := c.Prepare("history.search", `{"scope":"effective","mode":"remove","query":"a"}`); err == nil {
		t.Fatal("ambiguous term operation")
	}
	if _, err := c.Prepare("history.select", fmt.Sprintf(`{"mode":"replace","commits":[%q]}`, mid)); err != nil || h.choice == nil || h.choice.Row() != 1 || h.state.Selected().Len() != 0 {
		t.Fatal(err, h.choice)
	}
	if _, err := c.Prepare("history.select", `{"mode":"all"}`); err == nil {
		t.Fatal("missing row version")
	}
	for _, arg := range []string{"15", "49", "1.5"} {
		if _, err := c.Prepare("history.graph.spacing", fmt.Sprintf(`{"value":%q}`, arg)); err == nil {
			t.Fatal(arg)
		}
	}
	v, err := c.Prepare("history.graph.spacing", `{"value":" 32 "}`)
	if err != nil {
		t.Fatal(err)
	}
	h.spacing = 23
	if err := v.Apply(h, c.Start(t, "history.graph.spacing", v)); err == nil || h.spacing != 23 {
		t.Fatal("stale spacing installed")
	}
	e := c.Run(t, "history.graph.spacing", `{"value":"32"}`)
	featuretest.ExpectKinds(t, e, SpacingSaved)
	if h.spacing != 32 {
		t.Fatal(h.spacing)
	}
}
func TestAskLoadUsesExplicitModeAndNeverReadsRecords(t *testing.T) {
	h := &testHost{view: Conditions{History: true, Start: 1}}
	for _, rule := range Feature().Rules {
		if rule.ID == availableLoad {
			for _, v := range []struct {
				raw string
				ok  bool
			}{{"", true}, {`{"mode":"all"}`, true}, {`{"mode":"next"}`, false}} {
				reason := rule.Unavailable(h, feature.Question{Command: "history.load", Arguments: json.RawMessage(v.raw)})
				if (reason == "") != v.ok {
					t.Fatal(v, reason)
				}
			}
			return
		}
	}
	t.Fatal("missing load rule")
}
