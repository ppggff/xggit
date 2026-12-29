package app

// Cross-feature coordination. Recover the history reading policy and window for a recently
// visited page.

import (
	"context"
	"xggit/internal/feature/history"
	"xggit/internal/preferences"

	"xggit/internal/gitread"
)

type recentHistoryPolicy = preferences.HistoryPolicy

func readRecentHistoryPage(ctx context.Context, r *gitread.Repo, query gitread.Query, policy recentHistoryPolicy) (func(*page), error) {
	window, err := history.ReadRecentWindow(ctx, r, query, policy)
	if err != nil {
		return nil, err
	}
	return func(p *page) {
		p.installPageState(p.WithTitle(window.Title()))
		p.installTimeline(p.timeline.WithRecentWindow(window))
		p.installHistoryIndex(window.Index)
	}, nil
}
