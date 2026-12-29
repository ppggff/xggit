package app

// Native mount. Project discussion and Todo values and route actions.

import (
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationui"
	"xggit/internal/feature/discussion"
	"xggit/internal/preferences"

	"github.com/egoist/mygo/ui"
)

var englishCollaborationLabels = discussion.Labels(func(key string) string { return localize("en", key) })

func (a *App) collaborationModel(s *session, p *page, compact bool, override *collaboration.Anchor, locales ...string) collaborationui.Model {
	t := english.Text(locales)
	input := discussion.RenderInput{Notes: p.notes, Kind: p.Kind(), Local: a.collaboration.local}
	panel := discussion.PanelContext{
		Page: p.ID(), Repository: a.repositoryCommandKey(s), Failure: a.collaboration.err,
		Compact: compact, Hidden: p.info.Hidden(), NoHover: a.prefs.NoListHover("todo"), Available: a.collaboration.store != nil,
	}
	if len(locales) > 0 && preferences.Language(locales[0]) == "en" {
		panel.Labels = englishCollaborationLabels
	}
	m := input.Panel(panel, t)
	if a.collaboration.store == nil {
		return m
	}
	input.SelectAnchor(a.displayedCollaborationAnchor(s, p), override)
	space := a.collaborationSpace(s)
	state, projection := a.collaborationViewState(s)
	input.Worktree, input.Refs = p.repo.Location(), s.refs
	input.Split, input.Index, input.HashLength = a.tabLayouts[p.Kind()].PaneSplit, p.collaborationIndex, preferences.HashLength(a.prefs.HashLength)
	if input.NeedsLocations(compact) {
		input.Locations = a.currentWorkingCommentRows(s, p)
		input.LocationRevision = p.workingCommentLocations.Revision()
	}
	if input.NeedsIndex(compact) {
		input.IndexKey = a.collaborationIndexKeyForProjection(s, p, projection)
	}
	projection.Render(&m, state, &input, &p.collaborationList, &p.collaborationRows, t)
	m.MentionAuthors = discussion.MentionAuthors(m.Publish, func() []collaboration.CLIAuthorIdentity { return a.collaboration.store.MentionableAuthors(space) })
	return m
}
func (a *App) collaborationView(c *ui.Context, s *session, p *page, compact bool) {
	m := a.collaborationModel(s, p, compact, nil, c.Locale())
	if !compact && m.Error == "" {
		a.projectTodoFind(c, s, p, &m)
	}
	a.renderCollaborationModel(c, s, p, m)
}
func (a *App) renderCollaborationModel(c *ui.Context, s *session, p *page, m collaborationui.Model) {
	m.TodayMillis = discussion.LocalDayMillis(time.Now())
	mount := a.bindCollaborationMount(s, p, &m, false)
	a.collaborationInputMount = mount
	a.collaborationInputRendered = true
	a.consumeCollaborationActions(mount, collaborationui.Render(c, m, &a.collaborationUI))
}
func (a *App) consumeCollaborationActions(mount collaborationMount, actions []collaborationui.Action) {
	for action := range discussion.Actions(actions) {
		if !mount.live(a) {
			break
		}
		id, r, ok := mount.command(action)
		if !ok {
			continue
		}
		if discussion.Composer(action.ID) && !a.reconcileComposerInput(mount, action.ID, &r) {
			a.reportError("草稿已更新，请核对当前内容后重试")
			break
		}
		route := discussion.Route(action.ID, id, r)
		switch {
		case route.Settings:
			a.invokeCommand("settings.open", "button", discussionControlInput{Target: route.Target})
		case route.Page:
			a.invokePageCommand(id, "button", mount.owner, mount.page, discussionControlInput{Kind: route.Kind, Target: route.Target, Source: route.Source, Revision: route.Revision})
		default:
			if result := a.submitCollaboration(id, r); result.Error != nil {
				a.reportError(result.Error.Message)
				return
			}
		}
	}
}

type discussionControlInput struct {
	cmdexec.Empty
	Source     string `json:"source,omitempty"`
	Repository string `json:"repository,omitempty"`
	Page       string `json:"page,omitempty"`
	Target     string `json:"target,omitempty"`
	Revision   string `json:"revision,omitempty"`
	Kind       string `json:"kind,omitempty"`
}

func (v discussionControlInput) WithOwner(owner cmdexec.Address) cmdexec.Payload {
	v.Repository, v.Page = owner.Repository, owner.Page
	return v
}
