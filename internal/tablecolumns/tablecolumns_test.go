package tablecolumns

import (
	"math"
	"reflect"
	"strings"
	"testing"
)

var files = Table{IDs: []string{"name", "status", "stats"}, Titles: map[string]string{"": "name", "状态": "status", "Status": "status"}}

func TestApplyReplacesOnlyWhatIsGiven(t *testing.T) {
	current := Columns{Order: []string{"stats", "name"}, Widths: map[string]float32{"name": 200, "stats": 50}}
	for _, test := range []struct {
		name string
		edit Edit
		want Columns
	}{
		{"order", Edit{Order: []string{"name", "stats"}}, Columns{Order: []string{"name", "stats"}, Widths: current.Widths}},
		{"widths", Edit{Widths: []TextWidth{{"status", "10000"}, {"name", "0.5"}}}, Columns{Order: current.Order, Widths: map[string]float32{"status": 10000, "name": 0.5}}},
		{"no widths", Edit{Widths: []TextWidth{}}, Columns{Order: current.Order, Widths: map[string]float32{}}},
		{"reset", Edit{Reset: true}, Columns{}},
	} {
		got, err := files.Apply(current, test.edit)
		if err != nil || !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: %+v %v", test.name, got, err)
		}
	}
	changed, _ := files.Apply(current, Edit{Order: []string{"name"}})
	changed.Widths["name"] = 1
	changed, _ = files.Apply(current, Edit{Widths: []TextWidth{}})
	changed.Order[0] = "changed"
	if current.Widths["name"] != 200 || current.Order[0] != "stats" {
		t.Error("the result shares the current layout")
	}
}

func TestApplyRefuses(t *testing.T) {
	width := func(id, text string) Edit { return Edit{Widths: []TextWidth{{id, text}}} }
	for _, test := range []struct {
		edit Edit
		want string
	}{
		{Edit{}, "请提供列布局或恢复默认"},
		{Edit{Reset: true, Order: []string{}}, "不接受自定义布局"},
		{Edit{Reset: true, Widths: []TextWidth{}}, "不接受自定义布局"},
		{Edit{Order: []string{"name", "other"}}, "表格列 ID"},
		{Edit{Order: []string{"name", "name"}}, "表格列 ID"},
		{Edit{Widths: []TextWidth{{"name", "1"}, {"name", "2"}}}, "表格列宽"},
		{width("other", "1"), "表格列宽"},
		{width("name", "bad"), "表格列宽"},
		{width("name", "0"), "表格列宽"},
		{width("name", "-1"), "表格列宽"},
		{width("name", "10001"), "表格列宽"},
		{width("name", "NaN"), "表格列宽"},
		{width("name", "+Inf"), "表格列宽"},
	} {
		got, err := files.Apply(Columns{Order: []string{"name"}}, test.edit)
		if err == nil || !strings.Contains(err.Error(), test.want) || got.Order != nil {
			t.Errorf("%+v: %+v %v", test.edit, got, err)
		}
	}
}

func TestRestoreReadsTitlesOnlyInTheFirstVersion(t *testing.T) {
	nan, inf := float32(math.NaN()), float32(math.Inf(1))
	saved := Columns{Order: []string{"状态", "", "Status", "other", "stats"}, Widths: map[string]float32{"": 10, "Status": 20, "stats": 30, "other": 40}}
	want := Columns{Order: []string{"status", "name", "stats"}, Widths: map[string]float32{"name": 10, "status": 20, "stats": 30}}
	if got := files.Restore(saved, 0); !reflect.DeepEqual(got, want) {
		t.Errorf("version 0: %+v", got)
	}
	want = Columns{Order: []string{"stats"}, Widths: map[string]float32{"stats": 30}}
	if got := files.Restore(saved, 1); !reflect.DeepEqual(got, want) {
		t.Errorf("version 1: %+v", got)
	}
	for _, width := range []float32{0, -1, 10001, nan, inf} {
		if got := files.Restore(Columns{Widths: map[string]float32{"name": width}}, 1); len(got.Widths) != 0 {
			t.Errorf("width %v kept", width)
		}
	}
}

func TestLayoutIsDetachedAndOrdered(t *testing.T) {
	c := Columns{Order: []string{"b", "a"}, Widths: map[string]float32{"c": 3, "a": 1.25, "b": 2}}
	got := Of(c)
	if !reflect.DeepEqual(got, Layout{Order: []string{"b", "a"}, Widths: []Width{{"a", 1.25}, {"b", 2}, {"c", 3}}}) {
		t.Errorf("%+v", got)
	}
	got.Order[0] = "changed"
	if c.Order[0] != "b" {
		t.Error("the layout shares its order")
	}
	if text := (Width{"a", 1.25}).Text(); text != (TextWidth{"a", "1.25"}) {
		t.Error(text)
	}
	if text := (Width{"a", 0.1}).Text(); text.Width != "0.1" {
		t.Error(text)
	}
}
