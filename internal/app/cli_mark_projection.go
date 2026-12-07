package app

import (
	"xggit/internal/filebodyview"
)

func (a *App) cliBodyMarks(s *session, p *page) []filebodyview.Mark {
	var marks []filebodyview.Mark
	for i, group := range a.activeCLIMarks(s, p) {
		for _, item := range group.Items {
			t := item.Target
			switch {
			case t.Kind == "file-body":
				marks = append(marks, filebodyview.Mark{Number: item.Number, Region: true, Layer: i})
			case t.Start > 0 && a.prefs.AutomationContentRead:
				marks = append(marks, filebodyview.Mark{Number: item.Number, Side: t.Side, Start: t.Start, End: t.End, Layer: i})
			}
		}
	}
	return marks
}

func (a *App) cliMarkVisibility(p *page, item cliMarkItem) string {
	if item.Target.Kind == "todo-panel" {
		return "visible"
	}
	if native, ok := p.fileBodyComponentPose(); ok {
		for _, status := range native.MarkVisibility {
			if status.Number == item.Number {
				return status.Visibility
			}
		}
	}
	return "pending_paint"
}

func cliMarkItemCount(groups []cliMarkGroup) int {
	count := 0
	for _, group := range groups {
		count += len(group.Items)
	}
	return count
}

func (a *App) cliTodoMarkLayers(s *session, p *page) []int {
	var layers []int
	for i, group := range a.activeCLIMarks(s, p) {
		for _, item := range group.Items {
			if item.Target.Kind == "todo-panel" {
				layers = append(layers, i)
			}
		}
	}
	return layers
}
