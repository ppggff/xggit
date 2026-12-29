package app

// Cross-feature coordination. Build menu actions for a navigation target and validate them
// against the current projection.

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/sidebar"
	"xggit/internal/navigationview"
)

// Requests and original owners stay in Core. UI menu keys carry no executable
// payload and cannot retarget a later repository, page, reference or favorite.
type navigationMenuPlan struct {
	owner                                *session
	page, primary                        *page
	epoch, pageInstance, primaryInstance uint64
	run, token                           string
	requests                             map[string]UICommandRequest
}

func (a *App) newNavigationMenuPlan(owner *session) *navigationMenuPlan {
	p := &navigationMenuPlan{owner: owner, run: a.commandRun(), requests: map[string]UICommandRequest{}}
	if owner == nil {
		return p
	}
	p.epoch = owner.commandEpoch
	p.page = owner.current()
	if p.page != nil {
		p.pageInstance = p.page.commandInstance
	}
	if owner.pages.Len() > 0 {
		p.primary = owner.pages.At(0)
		p.primaryInstance = p.primary.commandInstance
	}
	p.token = a.navigationMenuToken(owner)
	return p
}

func (a *App) navigationMenuToken(owner *session) string {
	if owner == nil {
		return ""
	}
	current := ""
	if p := owner.current(); p != nil {
		current = a.pageMountScene("menu", owner, p)
	}
	primary := ""
	query := cmdkernel.Key(nil)
	if owner.pages.Len() > 0 {
		p := owner.pages.At(0)
		primary = fmt.Sprintf("%p:%d", p, p.commandInstance)
		query = p.timeline.NavigationQueryToken(&p.observations().keys)
	}
	executor, configurationErr := a.configuredExecutionForLocation(owner.repo.Location())
	errorKey := ""
	if configurationErr != nil {
		errorKey = configurationErr.Error()
	}
	// Recent observations and keyboard cursor do not alter these menu intents.
	// Applied scope, original target/ref, source and relevant preferences do.
	return cmdkernel.Key([]any{a.commandRun(), fmt.Sprintf("%p:%d", owner, owner.commandEpoch), owner.repo.Location(), current, primary, query, owner.referenceLookup().Token(), owner.current().sidebar.Filter(), owner.current().sidebar.Sort(), owner.current().sidebar.Mode(), owner.current().sidebar.Orders(), owner.current().sidebar.Collapsed(), owner.current().sidebar.FilterCollapsed(), owner.current().timeline.Included(), owner.current().timeline.Hidden(), owner.current().membership.Visible(), a.prefs.Stars[owner.repo.Identity()], executor, errorKey})
}
func (a *App) navigationMenuValid(plan *navigationMenuPlan) bool {
	if plan == nil || a.closing || plan.owner == nil || plan.run != a.commandRun() || a.current() != plan.owner || plan.owner.commandEpoch != plan.epoch || plan.owner.current() != plan.page || plan.page != nil && plan.page.commandInstance != plan.pageInstance || plan.owner.pages.Len() == 0 || plan.owner.pages.At(0) != plan.primary || plan.primary.commandInstance != plan.primaryInstance {
		return false
	}
	return a.navigationMenuToken(plan.owner) == plan.token
}
func recordMenuItem[T cmdexec.Payload](p *navigationMenuPlan, label, id string, args T, disabled, checked bool) navigationview.MenuItem {
	request := UICommandRequest{Version: UICommandSchema, ID: id, Arguments: cmdexec.EncodeArgs(args), Source: "menu"}
	key := p.token + ":" + id + ":" + cmdkernel.Key(request.Arguments)
	p.requests[key] = request
	return navigationview.MenuItem{Key: key, Label: label, Disabled: disabled, Checked: checked}
}

type referenceMenuInput = sidebar.MenuInput

func menuRequiresPage(id, kind, panel string) bool {
	d, ok := findCommand(id)
	return ok && commandNeedsPage(d, commandInput{Kind: kind, Panel: panel})
}
func (p *navigationMenuPlan) menuPage() sidebar.MenuPage {
	return sidebar.MenuPage{Present: p.page != nil, Required: menuRequiresPage}
}
func (a *App) referenceActions(s *session, p *page) sidebar.ReferenceActions {
	v := sidebar.ReferenceActions{
		Worktree: s.repo.Path, Branch: s.repo.Branch, HasPrimary: s.pages.Len() > 0,
		Refs: s.refs, Stars: a.prefs.Stars[s.repo.Identity()], Dynamic: p.dynamicReferences(),
		Decoration: sidebar.Decoration{Text: a.tr, Includes: func(name string) bool { return p.timeline.Includes(name) }, Excludes: func(name string) bool { return p.timeline.Excludes(name) }},
	}
	return v
}

// Build command requests only for the lifetime of the opening frame.
// Neither the rendered nodes nor the sidebar cache retain these ports.
func (a *App) sidebarMenu(plan *navigationMenuPlan) sidebar.MenuBuilder {
	s, p := plan.owner, plan.page
	m := sidebar.MenuBuilder{
		ReferenceActions: a.referenceActions(s, p), Page: plan.menuPage(),
		FavoritesSource: func() sidebar.Source { return a.sidebarSourceFor(s, p) },
		Copy:            func(kind, target string) (string, error) { return a.copyMetadata(s, p, kind, target) },
		Register: func(label, id string, args sidebar.MenuInput, disabled, checked, repository, page bool) navigationview.MenuItem {
			if repository {
				args.Repository = a.repositoryCommandKey(s)
			}
			if page {
				args.Page = p.ID()
			}
			return recordMenuItem(plan, label, id, args, disabled, checked)
		},
	}
	m.HasPrimary = plan.primary != nil
	if p != nil {
		m.PagePath = p.repo.Path
		m.Fixed = !p.dynamicReferences()
		m.Order = p.sidebar.Order
		m.GroupOrder = p.sidebar.Group
		m.ReferenceMode = p.timeline.ReferenceMode()
		m.HiddenCount = p.timeline.HiddenCountRefs()
		m.ScopeValues = func() (map[string]bool, map[string]bool) { return p.timeline.Included(), p.timeline.Hidden() }
	}
	return m
}
func (a *App) navigationReferenceMenu(plan *navigationMenuPlan, row sideRow) []navigationview.MenuItem {
	if plan.owner == nil {
		return nil
	}
	return a.sidebarMenu(plan).Reference(row)
}
