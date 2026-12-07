package themeview

import (
	"reflect"
	"testing"
)

func TestSnapshotContainersAndNativeThemeAreDetached(t *testing.T) {
	rows := []Row{{ID: "ui.Text", Hex: "#112233"}}
	themes := []Choice{{ID: "dark"}}
	groups := []Choice{{ID: "code"}}
	labels := map[string]string{"theme": "original"}
	s := New(Values{}, rows, themes, groups, labels)
	rows[0].ID = "bad"
	themes[0].ID = "bad"
	groups[0].ID = "bad"
	labels["theme"] = "bad"
	s.Rows()[0].Hex = "bad"
	s.Themes()[0].ID = "bad"
	s.Groups()[0].ID = "bad"
	if s.Rows()[0].ID != "ui.Text" || s.Rows()[0].Hex != "#112233" || s.Themes()[0].ID != "dark" || s.Groups()[0].ID != "code" || s.Text("theme") != "original" {
		t.Fatal("shared projection container")
	}
	var check func(reflect.Type)
	check = func(typ reflect.Type) {
		switch typ.Kind() {
		case reflect.Struct:
			for i := 0; i < typ.NumField(); i++ {
				check(typ.Field(i).Type)
			}
		case reflect.Array:
			check(typ.Elem())
		case reflect.String, reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
		default:
			t.Fatal("theme values gained writable/behavior field", typ)
		}
	}
	check(reflect.TypeFor[Values]())
	check(reflect.TypeFor[Row]())
	check(reflect.TypeFor[Choice]())
}
