package feature

import (
	"encoding/json"
	"reflect"
)

// Part is a piece of a feature's state that the workspace file keeps. Its saved
// form names the fields it owns in one record of that file; no other part may
// read or write them.
type Part struct {
	Record string
	saved  reflect.Type
	reload func([]byte) ([]byte, error)
}

// NewPart joins a state value, which gives its own saved form, with the function
// that restores it. Restoring installs values and never starts work.
func NewPart[T interface{ Save() S }, S any](record string, restore func(S) T) Part {
	return Part{record, reflect.TypeFor[S](), func(raw []byte) ([]byte, error) {
		var saved S
		if err := json.Unmarshal(raw, &saved); err != nil {
			return nil, err
		}
		return json.Marshal(restore(saved).Save())
	}}
}

// Saved is the struct whose fields the part owns.
func (p Part) Saved() reflect.Type { return p.saved }

// Reload restores a saved form and saves the result again.
func (p Part) Reload(raw []byte) ([]byte, error) { return p.reload(raw) }
