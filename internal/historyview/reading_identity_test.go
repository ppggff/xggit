package historyview

import (
	"reflect"
	"testing"
)

func TestReadingIdentityHasNoMutableLayoutOrProjectionData(t *testing.T) {
	v := Values{Projection: "projection", ComparisonView: "compare", Selected: []string{"a"}, Reading: Reading{Rows: "rows", Version: 1, GraphVersion: 2, ConditionVersion: 3, ColumnsVersion: 5, GraphX: 10, Columns: ColumnLayout{Order: []string{"hash"}}}}
	s := New(v, nil, Style{}, nil, nil)
	projection, comparison, reading := s.ReadingIdentity()
	if projection != "projection" || !comparison || !reflect.DeepEqual(reading, Reading{Rows: "rows", Version: 1, GraphVersion: 2, ConditionVersion: 3}) {
		t.Fatal(projection, comparison, reading)
	}
	if got := s.Values(); got.Reading.Columns.Order[0] != "hash" || got.Reading.GraphX != 10 || got.Selected[0] != "a" {
		t.Fatal(got)
	}
}
