package app

// Cross-feature coordination. Resolve the navigator target against the original workspace and
// decide whether to read a fixed file.

import (
	"fmt"
	"xggit/internal/cmdexec"
)

func (a *App) prepareVisit(command, repository, key string) (*readLifecycleIntent, error) {
	var recent *navVisit
	if command == "navigation.recent.open" {
		owner, _, err := a.commandOwnerPage(cmdexec.Address{Repository: repository}, func(p *page) bool { return p != nil })
		if err != nil {
			return nil, err
		}
		target, err := a.recentPageVisit(owner, key)
		if err != nil {
			return nil, err
		}
		if target.TargetVersion == 0 && target.PageKind.Traits().ByPath {
			return a.resolveFixedFileNavigation(command, key, target, owner, nil)
		}
		recent = &target
	}
	v, err := a.readingOrigin(command, cmdexec.Address{Repository: repository})
	if err != nil {
		return nil, err
	}
	v.recentPage = recent
	switch command {
	case "navigation.back":
		v.operation = visitStep(-1)
	case "navigation.forward":
		v.operation = visitStep(1)
	case "navigation.recent.open":
		v.operation = (*App).applyRecentVisit
	default:
		return nil, fmt.Errorf("missing formal reading resolver: %s", command)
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
