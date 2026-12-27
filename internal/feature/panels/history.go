package panels

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

type HistoryRequest struct {
	ProjectionToken string `json:"projectionToken,omitempty"`
	Mode            string `json:"mode,omitempty"`
}

// HistoryChange retains the versioned record list. Unversioned feedback
// may have changed by publication, so read or hide it on the live state.
type HistoryChange struct {
	token, kind   string
	read          bool
	before, after feature.PanelSummary
}

func (n State) historyFact(run string) feature.PanelSummary {
	return feature.PanelSummary{Panel: "notification", Key: n.Token(run), Count: len(n.history)}
}
func manageHistory(h Host, args HistoryRequest) (feature.Intent[Host], error) {
	state := h.Notices()
	run := h.Run()
	if args.ProjectionToken != state.Token(run) {
		return nil, fmt.Errorf("通知记录已变化")
	}
	v := HistoryChange{token: args.ProjectionToken, before: state.historyFact(run)}
	unread, _ := state.Unread()
	next := state
	switch args.Mode {
	case "read":
		v.kind = "panel.notification.read"
		v.read = true
		if unread > 0 {
			next = state.Read("")
		}
	case "clear-read":
		v.kind = "panel.notification.cleared"
		if state.Count() > unread {
			next = state.ClearRead()
		}
	default:
		return nil, fmt.Errorf("无效通知操作")
	}
	v.after = next.historyFact(run)
	return h.Mark(v)
}
func (v HistoryChange) Effect() (cmdkernel.Target, cmdkernel.Target, string, bool) {
	var b, z cmdkernel.Target
	feature.PanelFact.Set(&b, &v.before)
	feature.PanelFact.Set(&z, &v.after)
	return b, z, v.kind, v.before != v.after
}
func (v HistoryChange) Check(n State, run string) error {
	if n.Token(run) != v.token {
		return fmt.Errorf("通知记录已变化")
	}
	return nil
}
func (v HistoryChange) Apply(s State) State {
	if v.before == v.after {
		return s
	}
	if v.read {
		return s.Read("")
	}
	return s.ClearRead()
}
