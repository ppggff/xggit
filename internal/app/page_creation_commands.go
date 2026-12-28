package app

// Cross-feature coordination. Resolve page-opening arguments, saved searches and sidebar
// targets to workspace destinations.

import (
	"context"
	"fmt"
	"xggit/internal/feature/discussion"
	"xggit/internal/feature/sidebar"

	"xggit/internal/feature/navigator"
	"xggit/internal/feature/pages"

	"xggit/internal/cmdexec"

	"xggit/internal/pagekind"
)

func (a *App) pageCommandArguments(s *session, p *page) cmdexec.Address {
	return cmdexec.Address{Repository: a.repositoryCommandKey(s), Page: p.ID()}
}

type UISearchRecordState struct {
	ID       string `json:"id"`
	Worktree string `json:"worktree"`
	Revision string `json:"revision,omitempty"`
	Mode     string `json:"mode"`
	Kind     string `json:"kind"`
	Text     string `json:"text"`
	Starred  bool   `json:"starred"`
}

func (a *App) searchRecordStates(s *session) ([]UISearchRecordState, int) {
	items := a.prefs.Searches[recordKey(s.repo)]
	out := make([]UISearchRecordState, 0, min(128, len(items)))
	for _, v := range items[:min(128, len(items))] {
		out = append(out, UISearchRecordState{ID: v.ID, Worktree: v.Worktree, Revision: v.Revision, Mode: v.Mode, Kind: v.Query.Kind, Text: navigator.BoundedLabel(v.Query.Text), Starred: v.Starred})
	}
	return out, len(items)
}

func (a *App) resolveSidebarPageCreation(args sidebar.Navigate) (*readLifecycleIntent, error) {
	s := a.current()
	if s == nil {
		return nil, nil
	}
	row, key, ok := args.PageRow(func() string { return s.current().sidebar.Cursor() }, func() []sidebar.Row { rows, _ := a.sidebarRowsSnapshot(s); return rows })
	if !ok {
		return nil, nil
	}
	request, ok := pages.SidebarRequest(cmdexec.Address{Repository: a.repositoryCommandKey(s)}, row.Kind, row.Target, row.Path, func() string { return s.repo.Head })
	if !ok {
		return nil, nil
	}
	v, err := a.preparePageRequest(request)
	if err != nil {
		return nil, err
	}
	v.id, v.sideKey, v.state.Operation = "sidebar.navigate", key, "sidebar.navigate"
	return v, nil
}

// Reuse the addressed Todo tab when there are several in the same repository.
func (s *session) todoDestination(origin *page) *page {
	return discussion.TodoDestination(origin, s.pages.All(), func(p *page) bool { return p.notes.HasList() })
}

func (a *App) openTodoPage(s *session, origin *page, target string, newTab bool) error {
	_, err := a.openTodoPageDestination(s, origin, target, newTab, "")
	return err
}

func (a *App) openTodoPageDestination(s *session, origin *page, target string, newTab bool, comment string) (*page, error) {
	at := discussion.TodoTarget{Entry: target, Comment: comment}
	if !newTab {
		if dest := s.todoDestination(origin); dest != nil {
			plan, err := a.preparePageOpen(s, origin, pageOpenPlan{destination: dest, activate: true})
			if err != nil {
				return nil, err
			}
			before, after := a.lifecycleValue(s, origin, origin.repo, "reading"), a.lifecycleValue(s, dest, dest.repo, "activated")
			a.publishReadLifecycle(a.commands.active, "page.activated", before, after, func() {
				plan.install()
				dest.installTodoTarget(at, false)
			})
			return dest, nil
		}
	}
	dest := newPage(origin.repo, "Todo", pagekind.Todo)
	dest.installTodoTarget(at, true)
	restorePageSidebar(dest, capturePageSidebar(origin))
	if !a.addPage(s, dest) {
		return nil, fmt.Errorf("无法打开目标 Todo 页面")
	}
	return dest, nil
}

func (a *App) openSubmodulePage(s *session, source *page, revision, path string) {
	r := source.repo
	a.taskRepo(&source.sourceJob, r, "inspect-submodule", func(ctx context.Context) (func(), error) {
		module, err := pages.ReadModule(ctx, revision, path, r.FileEntry)
		if err != nil {
			return nil, err
		}
		return func() {
			p := newReadingPage(r, module.Title, module.Load)
			if !a.addReadingPage(s, p) {
				return
			}
			a.loadFile(p, p.files.First())
		}, nil
	})
}
