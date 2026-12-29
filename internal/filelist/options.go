// Package filelist owns how one page filters and arranges its file list. It
// holds values only: it reads no files, starts no tasks and does not know the
// commands or components that use it.
package filelist

import (
	"encoding/json"

	"xggit/internal/workspacesnapshot"
)

const (
	SortDefault        = "default"
	SortName           = "name"
	SortNameDescending = "name-desc"
)

// SortField identifies the value to compare. Computing it belongs to the
// feature that has the rows, never to the saved options.
type SortField uint8

const (
	InputOrder SortField = iota
	FileName
)

// SortChoice describes one selectable order. Only the default keeps the
// original sibling order.
type SortChoice struct {
	Value, Label string
	Field        SortField
	Descending   bool
}

// SortChoices returns independent values in menu and command order.
func SortChoices() []SortChoice {
	return []SortChoice{
		{Value: SortDefault, Label: "默认顺序"},
		{Value: SortName, Label: "名称升序", Field: FileName},
		{Value: SortNameDescending, Label: "名称降序", Field: FileName, Descending: true},
	}
}

func SortValues() []string {
	choices := SortChoices()
	values := make([]string, len(choices))
	for i, choice := range choices {
		values[i] = choice.Value
	}
	return values
}

func LookupSort(value string) (SortChoice, bool) {
	for _, choice := range SortChoices() {
		if choice.Value == value {
			return choice, true
		}
	}
	return SortChoice{}, false
}

// Order arranges siblings within a folder.
type Order struct {
	Sort         string `json:"sort"`
	FoldersFirst bool   `json:"foldersFirst"`
}

// stored keeps the default sort empty, as saved pages do. Options that behave
// the same therefore compare equal, including the zero value.
func (v Order) stored() Order {
	if _, known := LookupSort(v.Sort); !known || v.Sort == SortDefault {
		v.Sort = ""
	}
	return v
}

// View names which paths are listed and in what shape.
type View struct {
	Filter string `json:"filter"`
	Scope  string `json:"scope"`
	Layout string `json:"layout"`
}

// Summary is the public description used by receipts and state queries.
type Summary struct {
	Order
	View
}

// Options is immutable. An edit returns another value. The zero value is the
// default arrangement without a filter.
type Options struct {
	order  Order
	filter string
	// whole lists every path of the revision; otherwise only loaded folders.
	// flat lists paths without folders.
	whole, flat bool
}

func (o Options) Order() Order {
	v := o.order
	if v.Sort == "" {
		v.Sort = SortDefault
	}
	return v
}
func (o Options) Filter() string     { return o.filter }
func (o Options) Whole() bool        { return o.whole }
func (o Options) Flat() bool         { return o.flat }
func (o Options) FoldersFirst() bool { return o.order.FoldersFirst && !o.flat }

func (o Options) WithFilter(filter string) Options { o.filter = filter; return o }
func (o Options) WithWhole(whole bool) Options     { o.whole = whole; return o }

// Summary describes the options for a page. Only a revision's file tree can be
// partly loaded, so a change list has its own scope.
func (o Options) Summary(tree bool) Summary {
	v := Summary{Order: o.Order(), View: View{Filter: o.filter, Scope: "changes", Layout: "tree"}}
	if tree {
		v.Scope = "loaded"
		if o.whole {
			v.Scope = "all"
		}
	}
	if o.flat {
		v.Layout = "list"
	}
	return v
}

// Saved returns the parts of a saved page.
func (o Options) Saved() (filter string, layout workspacesnapshot.AppFilesLayout, order workspacesnapshot.AppFilesOrder) {
	return o.filter, workspacesnapshot.AppFilesLayout{WholeTree: o.whole, FlatFiles: o.flat},
		workspacesnapshot.AppFilesOrder{FileSort: o.order.Sort, FilesFoldersFirst: o.order.FoldersFirst}
}

func Restore(filter string, layout workspacesnapshot.AppFilesLayout, order workspacesnapshot.AppFilesOrder) Options {
	return Options{order: Order{Sort: order.FileSort, FoldersFirst: order.FilesFoldersFirst}.stored()}.WithView(filter, layout)
}

// WithView replaces what is listed and keeps the order.
func (o Options) WithView(filter string, layout workspacesnapshot.AppFilesLayout) Options {
	o.filter, o.whole, o.flat = filter, layout.WholeTree, layout.FlatFiles
	return o
}

// MarshalJSON lets state tokens include Options directly. Without it the
// private fields would encode as an empty object and hide every change.
func (o Options) MarshalJSON() ([]byte, error) {
	filter, layout, order := o.Saved()
	return json.Marshal(struct {
		Filter string
		workspacesnapshot.AppFilesLayout
		workspacesnapshot.AppFilesOrder
	}{filter, layout, order})
}
