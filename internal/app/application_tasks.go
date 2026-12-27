package app

// Cross-feature coordination. The window owns chooser and open tasks. Repositories own their
// module reads.

import (
	"xggit/internal/cmdexec"
)

func (a *App) chooserSlot() *cmdexec.Slot { return &a.chooseJob }
func (a *App) settleRepositoryOpen(status string, completed bool, message string) {
	a.openJob.SetOutcome(status, completed, message)
}
func (a *App) stopRepositoryOpen()               { a.openJob.Stop() }
func (a *App) repositoryOpenSlot() *cmdexec.Slot { return &a.openJob }
func (s *session) stopModuleRead()               { s.moduleJob.Stop() }
func (s *session) moduleReadSlot() *cmdexec.Slot { return &s.moduleJob }
