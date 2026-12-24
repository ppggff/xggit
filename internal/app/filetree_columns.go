package app

import (
	"fmt"
	"slices"
	"strconv"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/filetreeview"

	"github.com/egoist/mygo/ui"
)

func filesColumnsDefinition() commandDefinition {
	parameters := historyColumnsDefinition().Parameters
	for i := range parameters {
		if parameters[i].Name == "projectionToken" {
			parameters[i].Title = "文件列版本"
		}
	}
	return commandDefinition{contract: contract(availableBase, stateTabLayout, feature.ResultReading), handler: handleReadLifecycle, admission: feature.AdmitExplicitOwner, undo: undoNone, repository: true, page: true, action: "layout", UICommandSpec: UICommandSpec{ID: "files.columns", Title: "设置文件列布局", Parameters: parameters}}

}
func filesColumnID(id string) bool { return slices.Contains([]string{"name", "status", "stats"}, id) }
func (a *App) filesColumnsState(p *page) *UIHistoryColumns {
	if !readingPage(p) {
		return nil
	}
	v := historyColumnValues(a.tabLayouts[p.kind].Files)
	out := &UIHistoryColumns{Version: 1, Token: cmdkernel.Key(v), Order: slices.Clone(v.Order), Widths: []cmdexec.ColumnWidth{}}
	for _, width := range v.Widths {
		out.Widths = append(out.Widths, cmdexec.ColumnWidth{ID: width.ID, Width: strconv.FormatFloat(float64(width.Width), 'f', -1, 32)})
	}
	return out
}
func (a *App) prepareFilesColumns(p *page, args cmdexec.Args) (ui.TableLayout, error) {
	if !readingPage(p) {
		return ui.TableLayout{}, fmt.Errorf("当前页面不支持文件列布局")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.filesColumnsState(p).Token {
		return ui.TableLayout{}, fmt.Errorf("文件列布局已变化")
	}
	return prepareTableColumns(a.tabLayouts[p.kind].Files, args, filesColumnID)
}
func filesColumnsPresentation(layout ui.TableLayout) feature.PresentationSummary {
	v := historyColumnsPresentation(layout)
	v.Kind = "files-columns"
	return v
}
func filesColumnArguments(reading filetreeview.Reading) cmdexec.Args {
	args := cmdexec.Args{ColumnOrder: slices.Clone(reading.ColumnOrder), ColumnWidths: []cmdexec.ColumnWidth{}}
	for _, width := range reading.ColumnWidths {
		args.ColumnWidths = append(args.ColumnWidths, cmdexec.ColumnWidth{ID: width.ID, Width: strconv.FormatFloat(float64(width.Width), 'f', -1, 32)})
	}
	if len(args.ColumnOrder) == 0 && len(args.ColumnWidths) == 0 {
		args.Reset = cmdexec.Bool(true)
		args.ColumnOrder = nil
		args.ColumnWidths = nil
	}
	return args
}
func installSavedFilesColumns(layout ui.TableLayout, version int) ui.TableLayout {
	// Only current Chinese/English title keys are converted at snapshot install.
	out := ui.TableLayout{Widths: map[string]float32{}}
	idFor := func(id string) string {
		if version == 0 {
			switch id {
			case "":
				return "name"
			case "状态", "Status":
				return "status"
			case "行数", "Lines":
				return "stats"
			}
		}
		return id
	}
	for _, key := range layout.Order {
		id := idFor(key)
		if filesColumnID(id) && !slices.Contains(out.Order, id) {
			out.Order = append(out.Order, id)
		}
	}
	for key, width := range layout.Widths {
		id := idFor(key)
		if filesColumnID(id) && width > 0 && width <= 10000 && validHistoryCoordinate(float64(width)) {
			out.Widths[id] = width
		}
	}
	return out
}
