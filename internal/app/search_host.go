package app

import (
	"fmt"
	"strconv"
	"xggit/internal/cmdexec"
	"xggit/internal/feature"
	"xggit/internal/searchui"
	"xggit/internal/searchview"
	"xggit/internal/tablecolumns"

	"github.com/egoist/mygo/ui"
)

func (a *App) consumeSearchReport(port *searchCommandPort, report searchui.Report) error {
	f := port.frame
	if report.Scene != f.scene || report.DocumentID != f.document {
		return fmt.Errorf("搜索报告目标已变化")
	}
	if f.page.loadingSnapshot {
		return nil
	}
	if err := port.check(); err != nil {
		return err
	}
	for _, input := range report.Inputs {
		if input.Key != f.model.Values().Query.Key && input.Key != f.model.Values().RecordFilter.Key {
			return fmt.Errorf("未知搜索输入身份")
		}
		a.registerNativeInput(input.Key, input.Element)
	}
	f.page.captureSearchComponentPose()
	original := f.token
	if report.HasColumns {
		args := feature.ColumnArguments(tablecolumns.Layout{Order: report.Order, Widths: report.Widths})
		args.Repository, args.Page, args.ProjectionToken = f.owner.repo.Identity(), f.page.id, a.searchColumnsState(f.page).Token
		result := a.invokeCommand("search.columns", "button", args)
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		port.expected = a.searchFrameToken(f.owner, f.page)
	}
	if report.HasSplit {
		result := a.invokeCommand("layout.resize", "button", cmdexec.Args{Repository: f.owner.repo.Identity(), Page: f.page.id, Panel: "search-results", Value: strconv.FormatFloat(float64(report.Split), 'f', -1, 32)})
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		port.expected = a.searchFrameToken(f.owner, f.page)
	}
	for _, action := range report.Actions {
		if action.Scene != f.scene || action.DocumentID != f.document || action.Token != original || !port.valid() {
			return fmt.Errorf("搜索意图已失效")
		}
		if action.Source != "button" && action.Source != "menu" && action.Source != "shortcut" {
			return fmt.Errorf("未知搜索事件来源")
		}
		args := cmdexec.Args{Repository: f.owner.repo.Identity(), Page: f.page.id}
		id := ""
		switch action.Kind {
		case "control":
			request, ok := f.requests[action.Key]
			if !ok {
				return fmt.Errorf("搜索控件缺少正式命令")
			}
			request.Source = action.Source
			executed := a.ExecuteUICommand(request)
			if executed.Error != nil {
				return fmt.Errorf("%s", executed.Error.Message)
			}
		case "edit":
			id = "search.input"
			args.Query = cmdexec.Text(action.Value)
			if action.Name == "search-records" {
				args.Target = "search-records"
			} else if action.Name != "query" {
				return fmt.Errorf("未知搜索输入")
			}
		case "submit":
			id = "history.search"
			args.Kind = "code"
			args.Query = cmdexec.Text(action.Value)
			args.Regexp = cmdexec.Bool(f.model.Values().RegexpControl.Selected)
		case "records":
			id = "layout.panel"
			args.Panel = "search-records"
			args.Visible = cmdexec.Bool(action.Enabled)
		case "open":
			id = "search.open"
			args.Path, args.Line = action.Name, action.Value
		default:
			return fmt.Errorf("未知搜索语义意图")
		}
		if id != "" {
			result := a.invokeCommand(id, action.Source, args)
			if result.Error != nil {
				return fmt.Errorf("%s", result.Error.Message)
			}
		}
		port.expected = a.searchFrameToken(f.owner, f.page)
	}
	if report.DeliveryConsumed != 0 && report.DeliveryConsumed == f.model.Values().Delivery.Version && f.page.searchDelivery.Version == report.DeliveryConsumed {
		f.page.searchDelivery = searchview.Delivery{}
	}
	if report.Error != "" {
		return fmt.Errorf("%s", report.Error)
	}
	return nil
}
func (a *App) matchesView(c *ui.Context, s *session, p *page) {
	if s == nil || p == nil {
		return
	}
	a.bindClipboard(c)
	f := a.projectSearch(c, s, p)
	if a.searchUI == nil {
		a.searchUI = searchui.New()
	}
	a.searchMount.show(p, f.scene, (*page).captureSearchComponentPose, a.searchUI.ReleaseScenes)
	p.searchSource = pageSource[searchui.Source]{native: a.searchUI.Source(f.scene), owner: p, scene: f.scene, document: f.document}
	port, commands := a.bindSearchCommands(f)
	report := a.searchUI.Render(c, f.model, commands)
	if err := a.consumeSearchReport(port, report); err != nil {
		a.searchUI.Reject(f.scene)
		a.error = err.Error()
	}
}
