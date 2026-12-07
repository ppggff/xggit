package collaborationview

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"

	"github.com/egoist/mygo/ui"
	"xggit/internal/collaboration"
)

func jsonClone(m Model) Model {
	b, _ := json.Marshal(m)
	var out Model
	_ = json.Unmarshal(b, &out)
	return out
}

// Populate and mutate every reachable field: a future mutable field that is
// accidentally shallow-copied must fail the ownership test automatically.
func fillValue(v reflect.Value, text string) {
	if v.Type() == reflect.TypeFor[ui.Color]() {
		color := ui.Hex("#856422")
		if text == "changed" {
			color = ui.Hex("#227585")
		}
		v.Set(reflect.ValueOf(color))
		return
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString(text)
	case reflect.Bool:
		v.SetBool(text == "changed")
	case reflect.Int, reflect.Int64:
		v.SetInt(int64(len(text)))
	case reflect.Uint64:
		v.SetUint(uint64(len(text)))
	case reflect.Float32, reflect.Float64:
		v.SetFloat(float64(len(text)))
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			fillValue(v.Field(i), text)
		}
	case reflect.Pointer:
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		fillValue(v.Elem(), text)
	case reflect.Slice:
		if v.IsNil() {
			v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		}
		for i := 0; i < v.Len(); i++ {
			fillValue(v.Index(i), text)
		}
	case reflect.Map:
		if v.IsNil() {
			v.Set(reflect.MakeMap(v.Type()))
		}
		key := reflect.New(v.Type().Key()).Elem()
		key.SetString("key")
		item := reflect.New(v.Type().Elem()).Elem()
		fillValue(item, text)
		v.SetMapIndex(key, item)
	default:
		panic("extend field ownership test for " + v.Type().String())
	}
}
func TestCloneMatchesJSONAndOwnsEveryField(t *testing.T) {
	var m Model
	fillValue(reflect.ValueOf(&m).Elem(), "original 中文")
	want := jsonClone(m)
	got := Clone(m)
	if !reflect.DeepEqual(got, want) {
		t.Fatal("normal clone differs")
	}
	fillValue(reflect.ValueOf(&got).Elem(), "changed")
	if !reflect.DeepEqual(m, want) {
		t.Fatal("clone aliases source")
	}
}
func TestCloneJSONEdgeCompatibility(t *testing.T) {
	for _, m := range []Model{{}, {Entries: []collaboration.Entry{}, Collapsed: map[string]bool{}}, {Label: "bad\xff\xfe", TodoTitles: map[string]string{"k\xff": "v\xfe"}}, {Scroll: float32(math.NaN())}, {Split: float32(math.Inf(1))}} {
		if !reflect.DeepEqual(Clone(m), jsonClone(m)) {
			t.Fatal("JSON edge behavior changed")
		}
	}
}
