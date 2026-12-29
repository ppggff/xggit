package history

import (
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// A detached description of the displayed window, not its commits or index.
type Window struct {
	Start      int  `json:"start"`
	Loaded     int  `json:"loaded"`
	Total      int  `json:"total"`
	TotalKnown bool `json:"totalKnown"`
	HasMore    bool `json:"hasMore"`
}

var HistoryWindowFact = cmdkernel.NewFact[Window](280, "historyWindow")

func (s State) Window(index *gitread.HistoryIndex) Window {
	w := Window{Start: s.historyStart, Loaded: len(s.commits), HasMore: s.more}
	if index.TotalKnown() {
		w.TotalKnown, w.Total = true, index.Len()
	}
	return w
}

type Load struct {
	window Window
	query  gitread.Query
}

func (s State) PrepareLoad(c Conditions, mode string, index *gitread.HistoryIndex) (*Load, error) {
	if reason := c.Disabled("history.load", mode); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	return &Load{s.Window(index), s.query}, nil
}
func (v Load) Window() Window { return v.window }
func (v Load) Matches(s State, index *gitread.HistoryIndex) bool {
	return v.window == s.Window(index) && s.QueryMatches(v.query)
}

// Continue rechecks the applied traversal after handoff. An editable draft
// is never submitted, and all includes an omitted prefix of a located window.
func (v *Load) Continue(s State, index *gitread.HistoryIndex, c Conditions, mode string, unlimited bool, current func() bool) (bool, error) {
	if reason := c.Disabled("history.load", mode); reason != "" {
		return false, fmt.Errorf("%s", reason)
	}
	if !current() || !v.Matches(s, index) {
		return false, fmt.Errorf("历史范围已变化，请重新加载")
	}
	return mode == "all" || unlimited, nil
}
