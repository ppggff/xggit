package app

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"strconv"
	"xggit/internal/blameui"
	"xggit/internal/blameview"
)

func (a *App) consumeBlameReport(f blameFrame, report blameui.Report) error {
	if report.Scene != f.scene || report.DocumentID != f.document {
		return fmt.Errorf("Blame报告目标已变化")
	}
	if f.page.loadingSnapshot {
		return nil
	}
	if !a.blameFrameValid(f) {
		if len(report.Actions) == 0 && !report.HasColumns {
			return nil
		}
		return fmt.Errorf("Blame来源已变化")
	}
	if report.Error != "" {
		return fmt.Errorf("%s", report.Error)
	}
	f.page.captureBlameComponentPose()
	original := f.token
	if report.HasColumns {
		args := blameColumnArguments(report.Order, report.Widths)
		args.Repository, args.Page, args.ProjectionToken = f.owner.repo.Identity(), f.page.id, a.blameColumnsState(f.page).Token
		result := a.invokeCommand("blame.columns", "button", args)
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		f.token = a.blameFrameToken(f.owner, f.page)
	}
	for _, action := range report.Actions {
		if action.Scene != f.scene || action.DocumentID != f.document || action.Token != original || !a.blameFrameValid(f) {
			return fmt.Errorf("Blame意图已失效")
		}
		if action.Source != "button" && action.Source != "menu" && action.Source != "shortcut" {
			return fmt.Errorf("未知Blame事件来源")
		}
		args := uiCommandArgs{Repository: f.owner.repo.Identity(), Page: f.page.id, ProjectionToken: f.document, SelectionToken: f.model.Values().SelectionToken}
		id := ""
		switch action.Kind {
		case "select", "open":
			valid := false
			for i := 0; i < f.model.Document().Len(); i++ {
				row, _ := f.model.Document().Row(i)
				if row.Line == action.Line && row.OID == action.OID {
					valid = true
					break
				}
			}
			if !valid {
				return fmt.Errorf("原Blame行不存在")
			}
			args.Line, args.Target = strconv.Itoa(action.Line), action.OID
			if action.Kind == "select" {
				id = "blame.select"
				args.Reveal = uiBool(false)
			} else {
				id = "blame.open"
				args.ProjectionToken = ""
				args.SelectionToken = ""
			}
		case "previous-commit", "next-commit":
			id = "blame.move"
			args.Direction = action.Kind
		case "menu":
			request, ok := f.requests[action.Key]
			if !ok {
				return fmt.Errorf("Blame菜单缺少正式合同")
			}
			request.Source = action.Source
			result := a.ExecuteUICommand(request)
			if result.Error != nil {
				return fmt.Errorf("%s", result.Error.Message)
			}
			return nil
		default:
			return fmt.Errorf("未知Blame语义意图")
		}
		result := a.invokeCommand(id, action.Source, args)
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
		// A single native gesture submits one semantic intent. In particular Enter
		// coordinates selection and activation inside blame.open, without a new root.
		return nil
	}
	if report.DeliveryConsumed != 0 && report.DeliveryConsumed == f.model.Values().Delivery.Version && f.page.blameDelivery.Version == report.DeliveryConsumed {
		f.page.blameDelivery = blameview.Delivery{}
	}
	return nil
}
func (a *App) blameView(c *ui.Context, s *session, p *page) {
	if s == nil || p == nil {
		return
	}
	a.bindDiagnosticServices(c)
	f := a.projectBlame(c, s, p)
	if a.blameUI == nil {
		a.blameUI = blameui.New()
	}
	if a.blameMounted != p {
		a.blameMounted.captureBlameComponentPose()
	}
	a.blameUI.ReleaseScenes([]string{f.scene})
	a.blameMounted, a.blameRendered = p, true
	p.blameSource = a.blameUI.Source(f.scene)
	p.blameSourceOwner, p.blameSourceScene, p.blameSourceDocument = p, f.scene, f.document
	report := a.blameUI.Render(c, f.model)
	if err := a.consumeBlameReport(f, report); err != nil {
		a.blameUI.Reject(f.scene)
		a.error = err.Error()
	}
}
