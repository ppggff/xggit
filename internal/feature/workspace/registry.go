package workspace

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"

	"xggit/internal/feature"
)

// Parts joins the saved forms declared in Feature to their application
// adapters. It is used at startup only. An omitted adapter is a registration
// error, even if that particular feature is not open in the current session.
type Parts struct {
	declared map[reflect.Type]string
	used     map[reflect.Type]bool
}

func NewParts(parts []feature.Part) *Parts {
	p := &Parts{declared: make(map[reflect.Type]string), used: make(map[reflect.Type]bool)}
	for _, part := range parts {
		t := part.Saved()
		if t == nil {
			panic("missing workspace saved type")
		}
		if t.Kind() != reflect.Struct || part.Record == "" || p.declared[t] != "" {
			panic(fmt.Sprintf("invalid or repeated workspace part %v", t))
		}
		p.declared[t] = part.Record
	}
	return p
}
func (p *Parts) Complete() {
	for t, record := range p.declared {
		if !p.used[t] {
			panic(fmt.Sprintf("missing adapter for %s on %v", record, t))
		}
	}
}

// Binding connects a live owner L, a detached checkpoint S, and the frozen
// wire schema W. The two orders differ: input can only be restored after the
// page it belongs to, while capture can need its reading position first.
// A zero position means the binding does not participate in that direction.
type Binding[L, S, W any] struct {
	part             reflect.Type
	nested           string
	name             string
	save, restore    int
	capture, install func(*L, *S)
	encode           func(*S, *W)
	decode           func(*W, *S)
}

// SavedPart uses the exact saved type declared by the feature. A nested part
// belongs to a record embedded in W and additionally names that record.
func SavedPart[T, L, S, W any](save, restore int, capture, install func(*L, *S), encode func(*S, *W), decode func(*W, *S)) Binding[L, S, W] {
	t := reflect.TypeFor[T]()
	return Binding[L, S, W]{part: t, name: t.String(), save: save, restore: restore, capture: capture, install: install, encode: encode, decode: decode}
}
func (b Binding[L, S, W]) Nested(record string) Binding[L, S, W] { b.nested = record; return b }

// Coordinate is an application boundary such as page identity, installation
// of nested records or a migration of fields that predate page checkpoints.
func Coordinate[L, S, W any](name string, save, restore int, capture, install func(*L, *S), encode func(*S, *W), decode func(*W, *S)) Binding[L, S, W] {
	return Binding[L, S, W]{name: name, save: save, restore: restore, capture: capture, install: install, encode: encode, decode: decode}
}

type Table[L, S, W any] struct {
	capture, install []func(*L, *S)
	encode           []func(*S, *W)
	decode           []func(*W, *S)
}

// Register validates the complete application edge before making any hook
// callable. Save and restore are separate from lossless wire translation:
// reading a checkpoint does not apply defaults or replay an action.
func Register[L, S, W any](parts *Parts, entries ...Binding[L, S, W]) Table[L, S, W] {
	var t Table[L, S, W]
	record := reflect.TypeFor[W]().Name()
	names := map[string]bool{}
	saved, restored := map[int]bool{}, map[int]bool{}
	steps := slices.Clone(entries)
	for _, e := range steps {
		if e.name == "" || names[e.name] {
			panic(fmt.Sprintf("invalid or repeated adapter %q in %s", e.name, record))
		}
		names[e.name] = true
		if e.part != nil {
			want := record
			if e.nested != "" {
				want = e.nested
			}
			if parts.declared[e.part] != want || parts.used[e.part] {
				panic(fmt.Sprintf("unregistered or reused workspace part %v in %s", e.part, want))
			}
			parts.used[e.part] = true
		}
		if e.save < 0 || e.restore < 0 || (e.save == 0) != (e.capture == nil) || (e.restore == 0) != (e.install == nil) || (e.encode == nil) != (e.decode == nil) ||
			e.save == 0 && e.restore == 0 && e.encode == nil || e.part != nil && (e.capture == nil || e.install == nil || e.encode == nil) {
			panic(fmt.Sprintf("incomplete workspace adapter %s", e.name))
		}
		if e.save != 0 && saved[e.save] || e.restore != 0 && restored[e.restore] {
			panic(fmt.Sprintf("ambiguous workspace order for %s", e.name))
		}
		saved[e.save], restored[e.restore] = true, true
		if e.encode != nil {
			t.encode = append(t.encode, e.encode)
			t.decode = append(t.decode, e.decode)
		}
	}
	slices.SortFunc(steps, func(a, b Binding[L, S, W]) int { return cmp.Compare(a.save, b.save) })
	for _, e := range steps {
		if e.capture != nil {
			t.capture = append(t.capture, e.capture)
		}
	}
	slices.SortFunc(steps, func(a, b Binding[L, S, W]) int { return cmp.Compare(a.restore, b.restore) })
	for _, e := range steps {
		if e.install != nil {
			t.install = append(t.install, e.install)
		}
	}
	return t
}

// Methods visit the frozen order synchronously and never retain the live
// owner, the checkpoint or the wire record.
func (t Table[L, S, W]) Capture(live *L, out *S) {
	for _, save := range t.capture {
		save(live, out)
	}
}
func (t Table[L, S, W]) Install(live *L, in *S) {
	for _, restore := range t.install {
		restore(live, in)
	}
}
func (t Table[L, S, W]) Encode(v *S, w *W) {
	for _, encode := range t.encode {
		encode(v, w)
	}
}
func (t Table[L, S, W]) Decode(w *W, v *S) {
	for _, decode := range t.decode {
		decode(w, v)
	}
}
