package feature

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"xggit/internal/cmdkernel"
	"xggit/internal/commandschema"
)

// ValidateState checks the contract against the public snapshot type.
// It never loads a snapshot or runs a command.
func ValidateState(s StateContract, snapshot reflect.Type) error {
	if len(s.Owners) == 0 || len(s.Fields) == 0 || s.Default == "" || s.Save == "" || s.SaveFailure == "" || s.Restore == "" {
		return fmt.Errorf("missing state/default/save/restore contract")
	}
	for _, field := range s.Fields {
		if !StateFieldExists(snapshot, strings.Split(field, ".")) {
			return fmt.Errorf("missing UI state field: %s", field)
		}
	}
	for _, owner := range s.Owners {
		if !slices.Contains([]string{"application-settings", "repository", "page", "file", "current-run"}, owner) {
			return fmt.Errorf("invalid state owner: %s", owner)
		}
	}
	return nil
}

// StateFieldExists follows JSON field names through collections and pointers.
func StateFieldExists(t reflect.Type, path []string) bool {
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array || t.Kind() == reflect.Map {
		t = t.Elem()
	}
	if len(path) == 0 {
		return true
	}
	if t.Kind() != reflect.Struct {
		return false
	}
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		// Untagged embedded value structs promote their fields to the
		// enclosing JSON object. Do not follow named or recursive pointers.
		if f.Anonymous && f.Type.Kind() == reflect.Struct && f.Tag.Get("json") == "" && StateFieldExists(f.Type, path) {
			return true
		}
		if strings.Split(f.Tag.Get("json"), ",")[0] == path[0] {
			return StateFieldExists(f.Type, path[1:])
		}
	}
	return false
}

// ValidateResult checks the registered keys independently of the command's
// spelling. A query cannot declare tasks or business effects.
func ValidateResult(state StateID, result ResultID, r cmdkernel.ResultContract, query bool) error {
	if r.Effects == nil || r.TaskPolicies == nil || !query && len(r.Effects) == 0 || r.Tasks == "" || r.Notification == "" {
		return fmt.Errorf("missing actual effect/task/result contract")
	}
	if query && (state != StateObservation || result != ResultObservation) || !query && result == ResultObservation {
		return fmt.Errorf("query/action contract mismatch")
	}
	for _, kind := range r.Effects {
		if !validEffectRule(kind) {
			return fmt.Errorf("invalid actual effect contract: %s", kind)
		}
	}
	for _, policy := range r.TaskPolicies {
		if !slices.Contains([]string{"read", "transaction", "sequence-barrier"}, policy) {
			return fmt.Errorf("invalid task policy: %s", policy)
		}
	}
	if query && (len(r.Effects) > 0 || len(r.TaskPolicies) > 0) {
		return fmt.Errorf("query declares business effects or tasks")
	}
	return nil
}

func validEffectRule(rule string) bool {
	if strings.HasSuffix(rule, ".*") {
		rule = strings.TrimSuffix(rule, ".*")
	}
	return commandschema.BuiltinID(rule)
}
