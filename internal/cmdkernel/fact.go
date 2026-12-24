package cmdkernel

import (
	"bytes"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

// Fact is one kind of value a receipt can report about a target. The feature
// that reports it defines the kind; the kernel copies, compares and prints it.
type Fact[T any] struct{ kind *factKind }

type factKind struct {
	order int
	name  string
	clone func(any) any
	equal func(a, b any) bool
}

// FactValue is a fact with its kind, for use in Facts.
type FactValue struct {
	kind  *factKind
	value any
}

// Facts holds at most one value of each kind. A target copied by assignment
// shares it until Set replaces it.
type Facts []FactValue

var factKinds []*factKind

// NewFact defines a fact of plain values. order is its place in the JSON of a
// target and name its key there; both belong to the published format.
func NewFact[T comparable](order int, name string) Fact[T] {
	mustBePlain(name, reflect.TypeFor[T](), false)
	return defineFact(order, name, func(v T) T { return v }, func(a, b T) bool { return a == b })
}

// NewFactWith defines a fact that holds references and copies them itself.
func NewFactWith[T any](order int, name string, clone func(T) T, equal func(a, b T) bool) Fact[T] {
	mustBePlain(name, reflect.TypeFor[T](), true)
	return defineFact(order, name, clone, equal)
}

func defineFact[T any](order int, name string, clone func(T) T, equal func(a, b T) bool) Fact[T] {
	common := reflect.TypeFor[Target]()
	for i := range common.NumField() {
		if key, _, _ := strings.Cut(common.Field(i).Tag.Get("json"), ","); key == name {
			panic("receipt fact takes the name of a common field: " + name)
		}
	}
	for _, k := range factKinds {
		if k.order == order || k.name == name {
			panic(fmt.Sprintf("receipt facts %s and %s share a place or a name", k.name, name))
		}
	}
	kind := &factKind{order: order, name: name,
		clone: func(v any) any { c := clone(*v.(*T)); return &c },
		equal: func(a, b any) bool { return equal(*a.(*T), *b.(*T)) },
	}
	factKinds = append(factKinds, kind)
	return Fact[T]{kind}
}

// mustBePlain stops a receipt from holding a function, a channel or live state.
func mustBePlain(name string, t reflect.Type, references bool) {
	switch t.Kind() {
	case reflect.Struct:
		for i := range t.NumField() {
			mustBePlain(name, t.Field(i).Type, references)
		}
		return
	case reflect.Pointer, reflect.Slice:
		if references {
			mustBePlain(name, t.Elem(), references)
			return
		}
	case reflect.Array:
		mustBePlain(name, t.Elem(), references)
		return
	case reflect.String, reflect.Bool, reflect.Float32, reflect.Float64,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return
	}
	panic(fmt.Sprintf("receipt fact %s holds a %s", name, t))
}

// Of pairs v with its kind. A nil v reports nothing.
func (f Fact[T]) Of(v *T) FactValue {
	if v == nil {
		return FactValue{}
	}
	return FactValue{f.kind, v}
}

// In returns the fact a target reports, or nil.
func (f Fact[T]) In(t Target) *T {
	if v := t.Facts.find(f.kind); v != nil {
		return v.(*T)
	}
	return nil
}

// Set replaces the fact in t alone. A nil v removes it.
func (f Fact[T]) Set(t *Target, v *T) {
	facts := make(Facts, 0, len(t.Facts)+1)
	for _, old := range t.Facts {
		if old.kind != f.kind {
			facts = append(facts, old)
		}
	}
	if v != nil {
		facts = append(facts, f.Of(v))
	}
	t.Facts = facts
}

func (f Facts) find(kind *factKind) any {
	for _, v := range f {
		if v.kind == kind && kind != nil {
			return v.value
		}
	}
	return nil
}

func (f Facts) count() int {
	n := 0
	for _, v := range f {
		if v.kind != nil {
			n++
		}
	}
	return n
}

func (f Facts) clone() Facts {
	if f == nil {
		return nil
	}
	out := make(Facts, 0, len(f))
	for _, v := range f {
		if v.kind != nil {
			out = append(out, FactValue{v.kind, v.kind.clone(v.value)})
		}
	}
	return out
}

func (f Facts) equal(other Facts) bool {
	if f.count() != other.count() {
		return false
	}
	for _, v := range f {
		if v.kind == nil {
			continue
		}
		if same := other.find(v.kind); same == nil || !v.kind.equal(v.value, same) {
			return false
		}
	}
	return true
}

// MarshalJSONTo writes the facts by their place, then the common fields.
func (t Target) MarshalJSONTo(enc *jsontext.Encoder) error {
	facts := slices.DeleteFunc(slices.Clone(t.Facts), func(v FactValue) bool { return v.kind == nil })
	slices.SortFunc(facts, func(a, b FactValue) int { return a.kind.order - b.kind.order })
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return err
	}
	for _, v := range facts {
		if err := enc.WriteToken(jsontext.String(v.kind.name)); err != nil {
			return err
		}
		if err := jsonv2.MarshalEncode(enc, v.value); err != nil {
			return err
		}
	}
	type common Target
	data, err := jsonv2.Marshal(common(t), enc.Options())
	if err != nil {
		return err
	}
	members := jsontext.NewDecoder(bytes.NewReader(data))
	if _, err := members.ReadToken(); err != nil {
		return err
	}
	for members.PeekKind() != '}' {
		v, err := members.ReadValue()
		if err != nil {
			return err
		}
		if err := enc.WriteValue(v); err != nil {
			return err
		}
	}
	return enc.WriteToken(jsontext.EndObject)
}

// UnmarshalJSON fails: a target is reported, never read back.
func (*Target) UnmarshalJSON([]byte) error { return errors.New("a receipt target cannot be read back") }
