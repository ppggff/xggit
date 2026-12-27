package app

// Cross-feature coordination. Resolve page-opening arguments, saved searches and sidebar
// targets to workspace destinations.

import (
	"context"
	"fmt"
	"xggit/internal/feature/sidebar"

	"xggit/internal/feature/navigator"
	"xggit/internal/feature/pages"

	"xggit/internal/cmdexec"

	"xggit/internal/gitread"

	"xggit/internal/pagekind"
	"xggit/internal/readtarget"
)

func (a *App) pageCommandArguments(s *session, p *page) cmdexec.Address {
	return cmdexec.Address{Repository: a.repositoryCommandKey(s), Page: p.id}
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
	if args.Direction != "activate" {
		return nil, nil
	}
	s := a.current()
	if s == nil {
		return nil, nil
	}
	key := args.Target
	if key == "" {
		key = s.current().sidebar.Cursor()
	}
	rows, _ := a.sidebarRowsSnapshot(s)
	for _, row := range rows {
		if sidebarRowKey(row) != key || row.Header || row.Folder {
			continue
		}
		owner := cmdexec.Address{Repository: a.repositoryCommandKey(s)}
		var request pages.Request
		switch row.Kind {
		case "working":
			request = pages.Working(owner)
		case "stash":
			request = pages.Stash(owner, row.Target)
		case "submodule":
			request = pages.Submodule(owner, s.repo.Head, row.Path)
		case "file", "blame":
			request = pages.File(owner, row.Target, row.Path, row.Kind == "blame")
		case "worktree":
			request = pages.Worktree(owner, row.Path)
		default:
			return nil, nil
		}
		v, err := a.preparePageRequest(request)
		if err != nil {
			return nil, err
		}
		v.id, v.sideKey, v.state.Operation = "sidebar.navigate", key, "sidebar.navigate"
		return v, nil
	}
	return nil, nil
}

// Reuse the addressed Todo tab when there are several in the same repository.
func (s *session) todoDestination(origin *page) *page {
	if origin.notes.HasList() {
		return origin
	}
	for _, p := range s.pages.All() {
		if p.notes.HasList() {
			return p
		}
	}
	return nil
}

func (a *App) openTodoPage(s *session, origin *page, target string, newTab bool) error {
	_, err := a.openTodoPageDestination(s, origin, target, newTab, "")
	return err
}

func (a *App) openTodoPageDestination(s *session, origin *page, target string, newTab bool, comment string) (*page, error) {
	if !newTab {
		if dest := s.todoDestination(origin); dest != nil {
			plan, err := a.preparePageOpen(s, origin, pageOpenPlan{destination: dest, activate: true})
			if err != nil {
				return nil, err
			}
			before, after := a.lifecycleValue(s, origin, origin.repo, "reading"), a.lifecycleValue(s, dest, dest.repo, "activated")
			a.publishReadLifecycle(a.commands.active, "page.activated", before, after, func() {
				plan.install()
				if target != "" {
					dest.selectTodoEntry(target)
					if comment != "" {
						dest.selectTodoComment(target, comment)
					}
				}
			})
			return dest, nil
		}
	}
	dest := newPage(origin.repo, "Todo", pagekind.Todo)
	dest.selectTodoEntry(target)
	if comment != "" {
		dest.selectTodoComment(target, comment)
	}
	restorePageSidebar(dest, capturePageSidebar(origin))
	if !a.addPage(s, dest) {
		return nil, fmt.Errorf("无法打开目标 Todo 页面")
	}
	return dest, nil
}

func (a *App) openSubmodulePage(s *session, source *page, revision, path string) {
	r := source.repo
	a.taskRepo(&source.sourceJob, r, "inspect-submodule", func(ctx context.Context) (func(), error) {
		entry, err := r.FileEntry(ctx, revision, path)
		if err != nil {
			return nil, err
		}
		if entry.Mode != "160000" {
			return nil, fmt.Errorf("该路径不是子模块")
		}
		return func() {
			p := newReadingPage(r, "Submodule · "+path, readingLoad{ReadingTarget: readtarget.ReadingTarget{Comparison: gitread.Comparison{New: revision}}, mode: 1, files: []gitread.File{{Path: path, Mode: "160000", Status: "submodule"}}})
			if !a.addReadingPage(s, p) {
				return
			}
			a.loadFile(p, p.files.First())
		}, nil
	})
}
