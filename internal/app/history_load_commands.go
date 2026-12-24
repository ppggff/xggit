package app

import (
	"fmt"
	"reflect"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// A detached description of the displayed window, not its commits or index.
type UIHistoryWindow struct {
	Start      int  `json:"start"`
	Loaded     int  `json:"loaded"`
	Total      int  `json:"total"`
	TotalKnown bool `json:"totalKnown"`
	HasMore    bool `json:"hasMore"`
}

var historyWindowFact = cmdkernel.NewFact[UIHistoryWindow](280, "historyWindow")

func historyWindow(p *page) *UIHistoryWindow {
	if !hasHistory(p) {
		return nil
	}
	v := &UIHistoryWindow{Start: p.historyStart, Loaded: len(p.commits), HasMore: p.more}
	if p.historyIndex.TotalKnown() {
		v.TotalKnown, v.Total = true, p.historyIndex.Len()
	}
	return v
}

type historyLoadIntent struct {
	window UIHistoryWindow
	query  gitread.Query
}

func historyLoadDisabled(p *page, mode string) string {
	if !hasHistory(p) || p.restoreUnfinished() {
		return "当前页面不支持加载历史"
	}
	if p.primaryJob.Busy {
		return "请等待历史读取完成"
	}
	if !p.more && (mode != "all" || p.historyStart == 0) {
		return "当前范围已全部加载"
	}
	return ""
}

func prepareHistoryLoad(p *page, args cmdexec.Args) (*historyLoadIntent, error) {
	if reason := historyLoadDisabled(p, args.Mode); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	return &historyLoadIntent{window: *historyWindow(p), query: cloneUIQuery(p.query)}, nil
}

func (a *App) applyHistoryLoad(v *readLifecycleIntent) error {
	p := v.origin
	if reason := historyLoadDisabled(p, v.args.Mode); reason != "" {
		return fmt.Errorf("%s", reason)
	}
	if !v.originGuard.Matches(a.liveOpenPageGuard(v.owner, p)) || *historyWindow(p) != v.load.window || !reflect.DeepEqual(p.query, v.load.query) {
		return fmt.Errorf("历史范围已变化，请重新加载")
	}
	// Continuations use p.query and its existing HistoryIndex. Input drafts are
	// never submitted; all also covers an omitted prefix of a located window.
	a.historyMode(v.owner, p, true, v.args.Mode == "all" || a.prefs.HistoryBatch == 0)
	return nil
}
