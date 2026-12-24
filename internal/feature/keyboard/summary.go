package keyboard

import "xggit/internal/pagekind"

// Summary is where the focus is and where it can go, for queries.
type Summary struct {
	RequestSerial   uint64          `json:"requestSerial"`
	RequestedTarget string          `json:"requestedTarget,omitempty"`
	RestoringKey    string          `json:"restoringKey,omitempty"`
	Error           string          `json:"error,omitempty"`
	Key             string          `json:"key"`
	Region          string          `json:"region"`
	PendingKey      string          `json:"pendingKey"`
	Targets         []TargetSummary `json:"targets"`
}

type TargetSummary struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	Shortcut string `json:"shortcut,omitempty"`
	Disabled string `json:"disabledReason,omitempty"`
}

// Focus is what the components of the window report: the one that has the
// focus, the one it belongs to, and the one that gets it back after a restart.
type Focus struct{ Key, Context, Restoring string }

func (s State) Summary(place Place, focus Focus, text func(string) string) Summary {
	out := Summary{RequestSerial: s.serial, RequestedTarget: s.waiting.Target, RestoringKey: focus.Restoring, Error: s.failure, Key: focus.Key, Region: Region(focus.Context), PendingKey: s.waiting.Key, Targets: []TargetSummary{}}
	if out.Region == "history-search" && place.Kind == pagekind.Search {
		out.Region = "search-input"
	}
	for _, t := range targets {
		reason := ""
		if _, err := place.Key(t.id); err != nil {
			reason = text(err.Error())
		}
		out.Targets = append(out.Targets, TargetSummary{t.id, text(t.label), t.shortcut, reason})
	}
	return out
}
