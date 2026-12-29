package app

// Cross-feature coordination. Resolve the navigator target against the original workspace and
// decide whether to read a fixed file.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/feature/navigator"
)

func (a *App) prepareVisit(command, repository, key string) (*readLifecycleIntent, error) {
	request, invalid := navigator.RequestVisit(command)
	var recent *navVisit
	if request.Recent {
		owner, _, err := a.commandOwnerPage(cmdexec.Address{Repository: repository}, func(p *page) bool { return p != nil })
		if err != nil {
			return nil, err
		}
		target, err := a.recentPageVisit(owner, key)
		if err != nil {
			return nil, err
		}
		if target.FixedFile() {
			return a.resolveFixedFileNavigation(command, key, target, owner, nil)
		}
		recent = &target
	}
	v, err := a.readingOrigin(command, cmdexec.Address{Repository: repository})
	if err != nil {
		return nil, err
	}
	v.recentPage = recent
	if invalid != nil {
		return nil, invalid
	}
	if request.Recent {
		v.operation = (*App).applyRecentVisit
	} else if request.Delta < 0 {
		v.operation = visitStep(-1)
	} else {
		v.operation = visitStep(1)
	}
	a.guardPageRead(v, recent == nil)
	return a.finishReadPreparation(v)
}

func visitStep(delta int) readOperation {
	return func(a *App, e *cmdexec.Execution) error { return a.stepVisit(e, lifecycleOf(e).owner, delta) }
}
func (a *App) applyRecentVisit(e *cmdexec.Execution) error {
	v := lifecycleOf(e)
	a.openRecentPage(e, v.owner, *v.recentPage)
	return nil
}
