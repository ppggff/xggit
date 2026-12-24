package app

import (
	"fmt"

	"strings"
)

// Saved caret keys identify the semantic field; native clients additionally
// bind to its current owner instance. Rebuilding the same saved page ID cannot
// deliver an old pending native edit to the replacement page.
func (a *App) textLifetime(key string) string {
	run := a.commandRun()
	if strings.HasPrefix(key, "page/") {
		id, _, _ := strings.Cut(strings.TrimPrefix(key, "page/"), "/")
		owners := append([]*session{a.current()}, a.sessions.Snapshot()...)
		for _, s := range owners {
			if s == nil {
				continue
			}
			pages := s.pages.Snapshot()
			for _, p := range s.workPages {
				pages = append(pages, p)
			}
			for _, p := range pages {
				if p != nil && p.id == id {
					scene := uint64(0)
					if strings.HasSuffix(key, "/search-records") {
						scene = p.searchRecords.inputSession
					}
					if strings.HasSuffix(key, "/toc") && p.toc != nil {
						scene = p.toc.inputInstance
					}
					return fmt.Sprintf("%s:%d:%d:%d", run, s.commandEpoch, p.commandInstance, scene)
				}
			}
		}
		return run + ":unmounted-page"
	}
	if strings.HasPrefix(key, "repo/") {
		for _, s := range append([]*session{a.current()}, a.sessions.Snapshot()...) {
			if s == nil {
				continue
			}
			if s.repo != nil && key == "repo/"+s.repo.Identity()+"/sidebar" {
				return fmt.Sprintf("%s:%d", run, s.commandEpoch)
			}
		}
	}
	if strings.HasPrefix(key, "theme/") {
		role := ""
		if key == "theme/hex" {
			role = fmt.Sprintf("%d:%s", a.themeRoleInputSession, a.themeEditor.Role)
		}
		return fmt.Sprintf("%s:theme:%d:%s:%s:%s", run, a.themeInputSession, a.themeEditor.Draft.ID, a.themeEditor.Draft.Base, role)
	}
	if strings.HasPrefix(key, "catalog/") || strings.HasPrefix(key, "profile/") {
		return fmt.Sprintf("%s:catalog:%d:%s", run, a.catalog.inputSession, a.catalog.panel.Section)
	}
	if strings.HasPrefix(key, "version-files/") {
		v := a.versionFiles
		return fmt.Sprintf("%s:version-files:%d:%s:%s:%s", run, v.inputSession, v.Common, v.Worktree, v.Source)
	}
	if strings.HasPrefix(key, "commands/argument/") {
		return fmt.Sprintf("%s:form:%d:%s", run, a.commands.panel.inputSession, a.commands.panel.id)
	}
	if key == "command-library/query" {
		return fmt.Sprintf("%s:command-library:%d", run, a.commands.library.panelSession)
	}
	if key == "operations/filter" {
		return fmt.Sprintf("%s:operations:%d", run, a.actionView.session)
	}
	if key == "diagnostic/query" {
		return fmt.Sprintf("%s:diagnostic:%d", run, a.logs.State.Session())
	}
	if key == "navigator" {
		return fmt.Sprintf("%s:navigator:%d", run, a.navigator.inputSession)
	}
	if strings.HasPrefix(key, "settings/") {
		return fmt.Sprintf("%s:%d", run, a.settingsSession)
	}
	if strings.HasPrefix(key, "ssh/") {
		return fmt.Sprintf("%s:%d", run, a.connections.State.Session())
	}
	return run
}
