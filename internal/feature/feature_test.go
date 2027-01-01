package feature_test

import (
	"encoding/json"
	"errors"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
)

type request struct {
	Name string `json:"name"`
}

func TestQueryAnswersAndPreparesNothing(t *testing.T) {
	c := feature.NewQuery(feature.Definition{ID: "sample.ask", State: "settings"}, func(h *featuretest.Host, r request) (any, *cmdkernel.Error) {
		if r.Name == "" {
			return nil, &cmdkernel.Error{Code: "unknown"}
		}
		return h.Run() + r.Name, nil
	})
	if d := c.Definition(); !c.Query() || d.State != feature.StateObservation || d.Result != feature.ResultObservation || c.Arguments().Name() != "request" {
		t.Error(d, c.Query(), c.Arguments())
	}
	h := &featuretest.Host{}
	if v, failure := c.Answer(h, json.RawMessage(`{"name":"!"}`)); failure != nil || v != "run!" {
		t.Error(v, failure)
	}
	if _, failure := c.Answer(h, json.RawMessage(`{}`)); failure == nil || failure.Code != "unknown" {
		t.Error(failure)
	}
	if v, failure := c.Answer(h, json.RawMessage(`{"other":1}`)); v != nil || failure == nil || failure.Code != "invalid_arguments" {
		t.Error(v, failure)
	}
	other := feature.NewCommand(feature.Definition{ID: "sample.do"}, func(*featuretest.Host, request) (feature.Intent[*featuretest.Host], error) {
		t.Fatal("invalid payload reached the command")
		return nil, nil
	})
	for _, raw := range []string{`{"other":1}`, `{"name":false}`, `{"name":"valid"}{}`} {
		if prepared, err := other.Prepare(h, json.RawMessage(raw)); err == nil || feature.RejectionCode(err) != "invalid_arguments" || prepared.Intent != nil {
			t.Error(raw, err, prepared)
		}
	}
	if other.Query() {
		t.Error("a command that changes something is a query")
	}
}

type work struct{ starts, applies error }

func (v work) Start(*featuretest.Host) (feature.Start, error) {
	return feature.Start{Target: cmdkernel.Target{Path: "there"}}, v.starts
}
func (v work) Apply(*featuretest.Host, *cmdexec.Execution) error { return v.applies }

type reading struct{ work }

func (reading) TaskGuard(generation uint64) cmdkernel.Guard {
	return cmdkernel.Guard{SourceEpoch: generation}
}

func TestStepDoesTheWorkOfAnotherCommand(t *testing.T) {
	h, failure := &featuretest.Host{}, errors.New("failed")
	if _, err := feature.NewStep(h, feature.Intent[*featuretest.Host](work{starts: failure})); !errors.Is(err, failure) {
		t.Error(err)
	}
	v, err := feature.NewStep(h, feature.Intent[*featuretest.Host](work{applies: failure}))
	if err != nil || v.Target.Path != "there" || !errors.Is(v.Apply(nil), failure) {
		t.Error(v, err)
	}
	if g := v.TaskGuard(3); g.Owner != feature.Gone().Owner {
		t.Error("a step without work expects results", g)
	}
	v, err = feature.NewStep(h, feature.Intent[*featuretest.Host](reading{}))
	if err != nil || v.TaskGuard(3).SourceEpoch != 3 {
		t.Error("the work of the step has no guard", err)
	}
}
