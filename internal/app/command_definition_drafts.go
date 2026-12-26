// Cross-feature coordination. Join the definition store and workspace to editing, translation and sequence availability.
package app

import (
	"fmt"
	"path/filepath"
	"xggit/internal/commanddefs"
	"xggit/internal/feature"
	"xggit/internal/feature/palette"
)

func (a *App) loadCommandDefinitions() {
	r := &a.commands.definitions
	if a.resume == nil || a.resume.blocked || prefPath() == "" {
		r.Book = r.Unavailable("会话状态不可用，用户定义未加载")
		return
	}
	s, e := commanddefs.Open(filepath.Join(filepath.Dir(prefPath()), "commands"))
	if e != nil {
		r.Book = r.Unavailable(e.Error())
		return
	}
	r.store = s
	raw, key := s.Snapshot()
	r.Book = r.Load(raw, key, commandSchemas())
}
func (r *definitionRuntime) snapshotDrafts() savedDefinitionDrafts { return r.Book.Save() }
func (r *definitionRuntime) restoreDrafts(saved savedDefinitionDrafts) {
	r.Book = r.Book.Restore(saved)
	r.texts = map[string]*commandText{}
}
func (a *App) definitionState() UICommandDefinitionsState { return a.commandWindow().Definitions() }
func (a *App) definitionDraftToken(d *definitionDraft) string {
	return palette.DraftToken(a.commandRun(), fmt.Sprintf("%p", a.commands.definitions.store), d)
}
func (a *App) checkDefinitionDraft(d *definitionDraft) (*userCommandDefinition, []definitionIssue) {
	return a.commands.definitions.Check(d, commandSchemas())
}
func (a *App) definitionDirty(d *definitionDraft) bool { return a.commands.definitions.Dirty(d) }
func (a *App) definitionIssueText(s string) string     { return a.commandWindow().IssueText(s) }
func (a *App) definitionIssueLocation(s string) string { return a.commandWindow().IssueLocation(s) }
func (a *App) definitionIssues(v []definitionIssue) []definitionIssue {
	return a.commandWindow().Issues(v)
}
func (a *App) definitionRunDisabled(d *definitionDraft) string {
	return a.commandWindow().RunDisabled(d, a.sequenceDisabled)
}
func (a *App) savedDefinitionShortcut(id string) string { return a.commandWindow().ShortcutLabel(id) }
func (a *App) userCommandSpecs() []UICommandSpec {
	return a.commandWindow().UserSpecs(func() feature.CommandContract {
		return contract(availableUserSequence, stateDefinitions, feature.ResultSequence).info()
	}, a.sequenceDisabled)
}
