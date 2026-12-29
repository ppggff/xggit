package history

import (
	"maps"
	"xggit/internal/graph"
	"xggit/internal/historyread"
	"xggit/internal/stdwidgets"
)

// Arrival uses the latest published cursor and viewport when a traversal
// finishes. The original fold map need no longer agree with the live one.
type Arrival struct {
	Data        historyread.WindowResult
	Position    stdwidgets.ListPosition
	Top, Cursor string
	Window      Window
}
type ArrivalInput struct {
	Failed, More, Replacing, Saved, Staged bool
	Selected                               string
	Position                               stdwidgets.ListPosition
}

func (s State) Arrival(request historyread.WindowRequest, data historyread.WindowResult, v ArrivalInput) Arrival {
	if !v.Failed && !maps.Equal(s.folds, request.Folds) {
		data.Graph = graph.BuildIndexed(data.Commits, s.Folds())
	}
	a := Arrival{Data: data, Position: v.Position, Cursor: v.Selected, Window: Window{Start: s.Start(), Loaded: len(data.Commits), HasMore: data.More, TotalKnown: data.Index.TotalKnown()}}
	if v.More || !v.Saved {
		if v.Position.Row >= 0 && v.Position.Row < s.Visible() {
			a.Top = s.VisibleID(v.Position.Row)
		}
		a.Cursor = s.Cursor()
	}
	if !v.More || v.Replacing {
		a.Window.Start = request.Query.Skip
		if v.Staged {
			a.Window.Start = data.Start
		}
	}
	if a.Window.TotalKnown {
		a.Window.Total = data.Index.Len()
	}
	return a
}
