package cli

import (
	"iter"
	"xggit/internal/address"
	"xggit/internal/automation"
	"xggit/internal/cmdkernel"
	"xggit/internal/filelist"
	"xggit/internal/gitread"
)

// Capture the list options and highlight together. The body may still be
// showing the last accepted file, so no reader path belongs in this key.
type ObjectFiles struct {
	Mode, Side             int
	Scope, HighlightedPath string
	Comparison             gitread.Comparison
	Generation             uint64
	Options                filelist.Summary
	Count                  int
	InOrder, Highlighted   func() iter.Seq[gitread.File]
	Row                    func(gitread.File) gitread.File
	Address                func(gitread.File) (address.Address, bool)
}

func (list ObjectFiles) Summary() Data {
	options := list.Options
	return Data{"filter": options.Filter, "sort": options.Sort, "foldersFirst": options.FoldersFirst, "layout": options.Layout, "count": list.Count, "path": list.HighlightedPath, "mode": list.Mode}
}

func (list ObjectFiles) Items(out Data, r automation.ObjectRequest, repo WindowRepository, run, uri, page, region string, instance uint64) automation.Response {
	items := []Data{}
	files := list.InOrder()
	from, end := 0, 1
	if region == "files/selection" {
		files = list.Highlighted()
	} else {
		// A new highlight changes row output even before body delivery.
		// Changing the viewer alone no longer changes the list.
		key := cmdkernel.Key([]any{run, repo.Source, repo.Location, uri, page, instance,
			list.Comparison, list.Mode, list.Side, list.Scope, list.Generation, list.Options, list.HighlightedPath})
		var err error
		from, end, err = ObjectListPage(out, r, list.Count, 50, key)
		if err != nil {
			return Failure("cursor_expired", err)
		}
	}
	index := 0
	for f := range files {
		if index >= end {
			break
		}
		index++
		if index <= from {
			continue
		}
		row := list.Row(f)
		item := Data{"path": row.Path, "oldPath": row.OldPath, "status": row.Status, "selected": list.HighlightedPath == row.Path}
		if loc, ok := list.Address(f); ok {
			item["address"] = loc.String()
		}
		items = append(items, item)
	}
	out["items"] = items
	return ObjectOK(out)
}
