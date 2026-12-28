package app

// Native mount. Project discussion and Todo values and route actions.

import (
	"fmt"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationui"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/discussion"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"

	"github.com/egoist/mygo/ui"
)

var englishCollaborationLabels = discussion.Labels(func(key string) string { return localize("en", key) })

func (a *App) collaborationModel(s *session, p *page, compact bool, override *collaboration.Anchor, locales ...string) collaborationui.Model {
	t := localeText(locales)
	todo := p.todoListValue()
	m := collaborationui.Model{NoRowHover: a.prefs.NoListHover("todo"), Scroll: todo.Scroll, ListScroll: todo.ListScroll, Scene: p.ID() + "/collaboration", Repository: a.repositoryCommandKey(s), Page: p.ID(), Compact: compact, Collapsed: cloneFlags(p.notes.Collapsed()), Selected: todo.Selected, Thread: p.notes.Thread(), Query: todo.Query, Filter: todo.Filter, Editing: discussion.EditorTarget(p.notes.Editing()), Error: t(a.collaboration.err)}
	m.DetailsHidden = !compact && p.Kind() == pagekind.Todo && p.info.Hidden()
	if len(locales) > 0 && preferences.Language(locales[0]) == "en" {
		m.Labels = englishCollaborationLabels
	}
	if a.collaboration.store == nil {
		if m.Error == "" {
			m.Error = t("协作存储不可用")
		}
		return m
	}
	anchor := a.displayedCollaborationAnchor(s, p)
	if override != nil {
		anchor = *override
	}
	space := a.collaborationSpace(s)
	state, projection := a.collaborationViewState(s)
	input := discussion.RenderInput{Notes: p.notes, Kind: p.Kind(), Worktree: p.repo.Location(), Refs: s.refs, Anchor: anchor, Inline: override != nil, Split: a.tabLayouts[p.Kind()].PaneSplit, Local: a.collaboration.local, Index: p.collaborationIndex, HashLength: preferences.HashLength(a.prefs.HashLength)}
	if compact && override == nil && p.Kind() == pagekind.Working {
		input.Locations = a.currentWorkingCommentRows(s, p)
		input.LocationRevision = p.workingCommentLocations.revision
	}
	if !compact && todo.Branch != "" {
		input.IndexKey = a.collaborationIndexKeyForProjection(s, p, projection)
	}
	m = projection.Render(m, state, input, &p.collaborationList, &p.collaborationRows, t)
	if m.Publish != "" {
		m.MentionAuthors = cli.MentionAuthors(a.collaboration.store.MentionableAuthors(space))
	}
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
	m.TodayMillis = localDayMillis()
	mount := a.bindCollaborationMount(s, p, &m, false)
	a.collaborationInputMount = mount
	a.collaborationInputRendered = true
	a.consumeCollaborationActions(mount, collaborationui.Render(c, m, &a.collaborationUI))
}
func (a *App) consumeCollaborationActions(mount collaborationMount, actions []collaborationui.Action) {
	// Native edits from this frame must reach the existing draft command before
	// a header/selection action can detach their composer. Preserve other order.
	ordered := make([]collaborationui.Action, 0, len(actions))
	for _, action := range actions {
		if action.ID == "collaboration.draft" {
			ordered = append(ordered, action)
		}
	}
	for _, action := range actions {
		if action.ID != "collaboration.draft" {
			ordered = append(ordered, action)
		}
	}
	for _, action := range ordered {
		if !mount.live(a) {
			break
		}
		id, request, ok := mount.command(action)
		if !ok {
			continue
		}
		if (action.ID == "composer.publish" || action.ID == "collaboration.draft") && !a.reconcileComposerInput(mount, action.ID, &request) {
			a.reportError("草稿已更新，请核对当前内容后重试")
			break
		}
		if id == "collaboration.view" && request.Kind == "edit" && (request.Target == "drafts" || request.Target == "grants") {
			a.invokeCommand("settings.open", "button", discussionControlInput{Target: request.Target})
			continue
		}
		if action.ID == "todo.open" || action.ID == "comment.locate" || action.ID == "todo.item.open" {
			args := discussionControlInput{Target: request.Target, Source: request.Source, Revision: fmt.Sprint(request.ExpectedRevision)}
			if action.ID != "todo.item.open" {
				args.Source, args.Revision = "", ""
			}
			a.invokePageCommand(id, "button", mount.owner, mount.page, args)
			continue
		}
		if id == "clipboard.copy" {
			a.invokePageCommand(id, "button", mount.owner, mount.page, discussionControlInput{Kind: request.Kind, Target: request.Target})
			continue
		}
		if result := a.submitCollaboration(id, request); result.Error != nil {
			a.reportError(result.Error.Message)
			break
		}
	}
}

func localDayMillis() int64 {
	now := time.Now()
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, now.Location()).UnixMilli()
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
