package navigator

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/navigationview"
)

type EventInput struct {
	cmdexec.Empty
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Category        string  `json:"category,omitempty"`
	Direction       string  `json:"direction,omitempty"`
	Target          string  `json:"target,omitempty"`
	Query           *string `json:"query,omitempty"`
	Panel           string  `json:"panel,omitempty"`
}

type Event struct {
	Kind                             navigationview.ActionKind
	Source, Value, Target, Direction string
}

// ReportSequence lasts for one native report. An earlier completed edit
// changes which result set Submit must address, even in the same frame.
type ReportSequence struct{ input, selection bool }
type EventStep struct {
	ID                                 string
	Input                              EventInput
	Continue, Skip, Activate, UsesMenu bool
}

func (r *ReportSequence) Interpret(action Event, expected, selected string) (EventStep, error) {
	if action.Source != "button" && action.Source != "shortcut" && action.Source != "menu" && action.Source != "internal" && action.Source != "palette" {
		return EventStep{}, fmt.Errorf("未知跳转事件来源")
	}
	switch action.Kind {
	case navigationview.Input:
		r.input = true
		return EventStep{ID: "navigation.input", Input: EventInput{Query: cmdexec.Text(action.Value), ProjectionToken: expected}, Continue: true}, nil
	case navigationview.Category:
		return EventStep{ID: "navigation.input", Input: EventInput{Category: action.Value, ProjectionToken: expected}}, nil
	case navigationview.Select:
		r.selection = true
		if action.Target != "" && action.Target == selected {
			return EventStep{Skip: true}, nil
		}
		return EventStep{ID: "navigation.select", Input: EventInput{Target: action.Target, Direction: action.Direction, ProjectionToken: expected}, Continue: true}, nil
	case navigationview.Close:
		return EventStep{ID: "panel.close", Input: EventInput{Panel: "navigator"}}, nil
	case navigationview.Activate, navigationview.Submit:
		return EventStep{Activate: true}, nil
	case navigationview.MenuAction:
		return EventStep{UsesMenu: true}, nil
	default:
		return EventStep{}, fmt.Errorf("未知跳转意图")
	}
}
func (n Model[O, P]) ResolveSubmit(sequence ReportSequence, v *navigationview.Navigator, offered map[string]Candidate[O, P], candidate Candidate[O, P], ok bool) (Candidate[O, P], bool) {
	target := v.Selected
	if sequence.input || sequence.selection {
		target = n.Row()
	}
	if sequence.input && target >= 0 && target < n.Count() {
		return n.Candidate(target), true
	}
	if target >= 0 && target < len(v.Rows) {
		candidate, ok = offered[v.Rows[target].ID]
	}
	return candidate, ok
}
