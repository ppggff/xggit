package app

import (
	"path/filepath"
	"testing"
	"xggit/internal/feature/navigator"

	"xggit/internal/commandaudit"
)

// This is a reviewed structural classification, not a claim that every branch
// publishes a receipt or is undoable. Dispatcher/predicate source is separately
// fingerprinted by commandaudit so a changed route also requires review.
// This labels ordinary static routes. Group inverse coordination uses the same
// formal single-payload handlers for its actual retained completion prefix.
func reviewedCommandRoute(d commandDefinition) string {
	if !commandBinding(d.handler).Valid {
		return "missing-handler"
	}
	if commandBinding(d.handler).Query {
		return "query"
	}
	return "dedicated"
}

func TestReviewedCommandRoutes(t *testing.T) {
	root, err := commandaudit.FindRoot(".")
	if err != nil {
		t.Fatal(err)
	}
	p, err := commandaudit.LoadPolicy(filepath.Join(root, "internal/commandaudit/reviews.json"))
	if err != nil {
		t.Fatal(err)
	}
	report, err := commandaudit.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	literals := map[string]bool{}
	handlers := map[string]string{}
	policies := map[string]commandaudit.Command{}
	for _, c := range report.Commands {
		literals[c.ID] = true
		handlers[c.ID] = c.Handler
		policies[c.ID] = c
	}
	seen := map[string]bool{}
	for _, d := range commandDefinitions() {
		route := reviewedCommandRoute(d)
		t.Logf("route %s %s", d.ID, route)
		if seen[d.ID] || !literals[d.ID] {
			t.Errorf("duplicate or unscanned command definition: %s", d.ID)
		}
		seen[d.ID] = true
		if handlers[d.ID] != string(d.handler) {
			t.Errorf("declared/runtime handler mismatch: %s: %s / %s", d.ID, handlers[d.ID], d.handler)
		}
		if c := policies[d.ID]; c.Admission != string(d.admission) || c.Undo != string(d.undo) {
			t.Errorf("declared/runtime target or inverse contract mismatch: %s", d.ID)
		}
		if p.Commands[d.ID].Route != route {
			t.Errorf("review command execution route: %s: %s -> %s", d.ID, p.Commands[d.ID].Route, route)
		}
	}
	if len(seen) != len(p.Commands) || len(seen) != len(literals) {
		t.Errorf("runtime catalog, literal scanner and route reviews disagree: %d/%d/%d", len(seen), len(literals), len(p.Commands))
	}
}

func TestNavigatorKindsHaveStableCommandMappings(t *testing.T) {
	for kind := range navigator.Kinds() {
		if kind == "command" {
			continue
		}
		id, _ := navigatorCommand(navCandidate{Kind: kind, Target: "target", Path: "file"})
		if _, ok := findCommand(id); !ok {
			t.Errorf("navigator kind %q can fall back outside the command system: %q", kind, id)
		}
	}
	for _, d := range commandDefinitions() {
		id, _ := navigatorCommand(navCandidate{Kind: "command", Command: d.ID})
		if id != d.ID {
			t.Errorf("builtin navigator command lost its identity: %s -> %s", d.ID, id)
		}
	}
}
