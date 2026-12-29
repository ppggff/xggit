package undo

import (
	"fmt"
	"slices"
	"xggit/internal/feature"
)

// Registry is built once at startup. Duplicate claims would make a
// persisted kind ambiguous, so registration fails before the first command.
type Registry[T feature.Inverse] struct {
	actions  map[string]T
	policies map[feature.Undo]feature.UndoPolicy
}

func Register[T feature.Inverse](actions []T, policies []feature.UndoPolicy) (Registry[T], error) {
	r := Registry[T]{actions: make(map[string]T), policies: make(map[feature.Undo]feature.UndoPolicy)}
	for _, action := range actions {
		k := action.Kind()
		if _, seen := r.actions[k]; seen || k == "" || action.Origin() == "" {
			return Registry[T]{}, fmt.Errorf("invalid or duplicate inverse %q", k)
		}
		r.actions[k] = action
	}
	for _, p := range policies {
		if r.HasPolicy(p.ID) || p.ID == "" || p.ID == "none" || p.Condition == "" || len(p.Kinds) == 0 {
			return Registry[T]{}, fmt.Errorf("invalid or duplicate undo policy %q", p.ID)
		}
		for i, k := range p.Kinds {
			if _, ok := r.Lookup(k); !ok || slices.Contains(p.Kinds[:i], k) {
				return Registry[T]{}, fmt.Errorf("undo policy %q has missing or repeated inverse %q", p.ID, k)
			}
		}
		p.Kinds = slices.Clone(p.Kinds)
		r.policies[p.ID] = p
	}
	return r, nil
}
func (r Registry[T]) Lookup(k string) (T, bool)      { v, ok := r.actions[k]; return v, ok }
func (r Registry[T]) HasPolicy(id feature.Undo) bool { _, ok := r.policies[id]; return ok }
func (r Registry[T]) Policy(id feature.Undo) (feature.UndoPolicy, bool) {
	p, ok := r.policies[id]
	p.Kinds = slices.Clone(p.Kinds)
	return p, ok
}

func (r Registry[T]) Origin(kind string) string {
	if rule, ok := r.Lookup(kind); ok {
		return rule.Origin()
	}
	return ""
}

// AcceptsCommand distinguishes a declared lack of undo from an unknown policy.
func (r Registry[T]) AcceptsCommand(id feature.Undo) bool {
	return id == "none" || r.HasPolicy(id)
}

func (r Registry[T]) CommandPolicy(id feature.Undo) feature.CommandUndoPolicy {
	if id == "none" {
		return feature.CommandUndoPolicy{Mode: "none"}
	}
	if policy, ok := r.Policy(id); ok {
		return feature.CommandUndoPolicy{Mode: "state", Kinds: policy.Kinds, Condition: policy.Condition}
	}
	return feature.CommandUndoPolicy{}
}
