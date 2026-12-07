package logview

import "xggit/internal/stdreader"

import "xggit/internal/stdwidgets"

import (
	"github.com/egoist/mygo/ui/editor"
	"reflect"
	"testing"
)

// External SDK types must stay value-only, except these explicitly cloned
// reading fields. A future SDK reference cannot silently cross this boundary.
func TestSDKProjectionTypesHaveNoUnclonedReferences(t *testing.T) {
	var pure func(reflect.Type)
	pure = func(typ reflect.Type) {
		switch typ.Kind() {
		case reflect.Struct:
			for i := 0; i < typ.NumField(); i++ {
				pure(typ.Field(i).Type)
			}
		case reflect.Array:
			pure(typ.Elem())
		case reflect.Bool, reflect.String, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		default:
			t.Fatalf("SDK projection gained reference/behavior: %s", typ)
		}
	}
	pure(reflect.TypeFor[editor.Theme]())
	pure(reflect.TypeFor[stdwidgets.ListPosition]())
	typ := reflect.TypeFor[stdreader.ReadingState]()
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		switch field.Name {
		case "Selections", "FindScope", "Folds":
			if field.Type.Kind() != reflect.Slice {
				t.Fatal("reading clone contract changed", field.Name)
			}
			pure(field.Type.Elem())
		case "GoToOrigin":
			if field.Type.Kind() != reflect.Pointer {
				t.Fatal("origin clone contract changed")
			}
			pure(field.Type.Elem())
		default:
			pure(field.Type)
		}
	}
}

func TestSnapshotOwnsEveryContainerAndReadingOrigin(t *testing.T) {
	reading := stdreader.ReadingState{Selections: []editor.Selection{{Anchor: 1, Head: 3}}, FindScope: []editor.Selection{{Anchor: 2, Head: 4}}, Folds: [][2]int{{1, 3}}, GoToOrigin: &stdreader.ReadingOrigin{}}
	rows := []Row{{Key: "r/1"}}
	filters := []FilterField{{Choices: []Choice{{Value: "all"}}}}
	labels := map[string]string{"x": "label"}
	s := New(Values{}, Detail{}, Body{Text: "immutable", Reading: reading}, rows, filters, nil, labels)
	want := s.Body().Reading
	reading.Selections[0].Head = 99
	reading.FindScope[0].Head = 99
	reading.Folds[0][1] = 99
	reading.GoToOrigin.X = 99
	rows[0].Key = "mutated"
	filters[0].Choices[0].Value = "mutated"
	labels["x"] = "mutated"
	got := s.Body()
	got.Reading.Selections[0].Head = 88
	got.Reading.FindScope[0].Head = 88
	got.Reading.Folds[0][1] = 88
	got.Reading.GoToOrigin.X = 88
	s.Rows()[0].Key = "mutated"
	s.Filters()[0].Choices[0].Value = "mutated"
	if !reflect.DeepEqual(s.Body().Reading, want) || s.Rows()[0].Key != "r/1" || s.Filters()[0].Choices[0].Value != "all" || s.Text("x") != "label" {
		t.Fatal("projection shared writable storage")
	}
}
