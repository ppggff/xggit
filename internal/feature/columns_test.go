package feature

import (
	"reflect"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/tablecolumns"
)

var sampleTable = tablecolumns.Table{IDs: []string{"name", "size"}}

func TestArrangeColumnsNeedsTheLayoutThatWasSeen(t *testing.T) {
	current := tablecolumns.Columns{Order: []string{"size", "name"}, Widths: map[string]float32{"size": 40.5}}
	seen := NewColumnsState(current)
	if seen.Version != 1 || !reflect.DeepEqual(seen.Order, current.Order) || !reflect.DeepEqual(seen.Widths, []cmdexec.ColumnWidth{{ID: "size", Width: "40.5"}}) {
		t.Fatalf("%+v", seen)
	}
	args := ColumnsRequest{ProjectionToken: seen.Token, ColumnOrder: []string{"name", "size"}}
	got, err := ArrangeColumns("文件", sampleTable, current, args)
	if err != nil || !reflect.DeepEqual(got, tablecolumns.Columns{Order: args.ColumnOrder, Widths: current.Widths}) {
		t.Fatal(got, err)
	}
	if _, err = ArrangeColumns("文件", sampleTable, got, args); err == nil || err.Error() != "文件列布局已变化" {
		t.Error(err)
	}
	args = ColumnsRequest{ColumnWidths: []cmdexec.ColumnWidth{{ID: "name", Width: "90"}}}
	if got, err = ArrangeColumns("文件", sampleTable, current, args); err != nil || !reflect.DeepEqual(got, tablecolumns.Columns{Order: current.Order, Widths: map[string]float32{"name": 90}}) {
		t.Error(got, err)
	}
	args.ColumnWidths[0].ID = "other"
	if _, err = ArrangeColumns("文件", sampleTable, current, args); err == nil {
		t.Error("an unknown column was accepted")
	}
	if got, err = ArrangeColumns("文件", sampleTable, current, ColumnsRequest{Reset: true}); err != nil || got.Order != nil || got.Widths != nil {
		t.Error(got, err)
	}
	if _, err = ArrangeColumns("文件", sampleTable, current, ColumnsRequest{Reset: false}); err == nil {
		t.Error("a command that asks for nothing was accepted")
	}
}

func TestColumnArgumentsRoundTrip(t *testing.T) {
	layout := tablecolumns.Layout{Order: []string{"size", "name"}, Widths: []tablecolumns.Width{{ID: "name", Width: 12.25}}}
	args := ColumnArguments(layout)
	got, err := ArrangeColumns("文件", sampleTable, tablecolumns.Columns{}, ColumnsRequestOf(args))
	if args.Reset != nil || err != nil || !reflect.DeepEqual(tablecolumns.Of(got), layout) {
		t.Error(args, got, err)
	}
	if args = ColumnArguments(tablecolumns.Layout{Order: layout.Order}); args.Reset != nil || len(args.ColumnOrder) != 2 {
		t.Error("only the order is arranged", args)
	}
	if args = ColumnArguments(tablecolumns.Layout{Widths: layout.Widths}); args.Reset != nil || len(args.ColumnWidths) != 1 {
		t.Error("only a width is arranged", args)
	}
	if args = ColumnArguments(tablecolumns.Layout{}); args.Reset == nil || !*args.Reset || args.ColumnOrder != nil || args.ColumnWidths != nil {
		t.Error("an empty layout is the default one", args)
	}
	args.ProjectionToken, args.Repository, args.Page = "seen", "/repo", "page"
	if got := ColumnsRequestOf(args); !reflect.DeepEqual(got, ColumnsRequest{Reset: true, ProjectionToken: "seen", Repository: "/repo", Page: "page"}) {
		t.Error("the request lost an argument", got)
	}
}

func TestColumnParametersNameTheTable(t *testing.T) {
	var names []string
	for _, p := range ColumnParameters("搜索") {
		names = append(names, p.Name)
		if p.Name == "projectionToken" && p.Title != "搜索列版本" {
			t.Error(p.Title)
		}
		for _, field := range p.Fields {
			if !field.Required {
				t.Error("a width needs its column", field)
			}
		}
	}
	if !reflect.DeepEqual(names, []string{"columnOrder", "columnWidths", "reset", "projectionToken", "repository", "page"}) {
		t.Error(names)
	}
	if got := ColumnsPresentation("files-columns", tablecolumns.Columns{Order: []string{"name"}, Widths: map[string]float32{"name": 3}}); got.Kind != "files-columns" || got.Field != "columns" || got.Value != `{"Order":["name"],"Widths":[{"ID":"name","Width":3}]}` {
		t.Errorf("%+v", got)
	}
}
