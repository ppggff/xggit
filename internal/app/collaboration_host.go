package app

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationui"
	"xggit/internal/collaborationview"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
	"xggit/internal/workingcommentread"

	"github.com/egoist/mygo/ui"
)

func collaborationDraft(state collaboration.State, space, pageID, editing string) (collaboration.Request, string, error) {
	r := collaboration.Request{Repository: space, Page: pageID, DraftID: pageID + "/" + editing, Kind: editing}
	parts := strings.SplitN(editing, ":", 3)
	if len(parts) < 2 {
		return r, "", fmt.Errorf("草稿目标无效")
	}
	id := parts[1]
	cmd := ""
	switch parts[0] {
	case "anchor":
		anchor, err := parseAnchorEditor(editing)
		if err != nil {
			return r, "", fmt.Errorf("评论锚点无效")
		}
		r.Anchor, r.Kind, r.OID = anchor, anchor.Kind, anchor.OID
		cmd = "thread.create"
	case "todo":
		if id == "new" || id == "new-composite" {
			cmd = "todo.create"
			if id == "new-composite" {
				r.TodoType = collaboration.TodoComposite
			}
		} else {
			t, ok := state.Todos[id]
			if !ok || t.Space != space {
				return r, "", fmt.Errorf("事项不可用")
			}
			cmd = "todo.update"
			r.Target = id
			r.Title = t.Title
			r.Body = t.Body
			r.ExpectedRevision = t.Revision
		}
	case "item-note":
		t := state.Todos[id]
		if t.ID == "" || t.Space != space || len(parts) != 3 {
			return r, "", fmt.Errorf("引用所属事项不可用")
		}
		index := slices.IndexFunc(t.Items, func(item collaboration.TodoItem) bool { return item.ID == parts[2] })
		if index < 0 {
			return r, "", fmt.Errorf("引用条目不可用")
		}
		cmd = "todo.update"
		r.Target, r.Body, r.ExpectedRevision = id, t.Items[index].Note, t.Revision
	case "reply-to":
		co, ok := state.Comments[id]
		if !ok || state.Threads[co.Thread].Space != space {
			return r, "", fmt.Errorf("父评论不可用")
		}
		r.Target, r.Parent = co.Thread, co.ID
		r.ExpectedRevision = state.Threads[co.Thread].Revision
		cmd = "comment.reply"
	case "reply", "convert":
		t, ok := state.Threads[id]
		if !ok || t.Space != space {
			return r, "", fmt.Errorf("讨论不可用")
		}
		r.Target = id
		r.ExpectedRevision = t.Revision
		cmd = "comment.reply"
		if parts[0] == "convert" {
			cmd = "todo.create-from-thread"
			r.Title = "跟进讨论"
			for _, co := range state.Comments {
				if co.Thread == id && !co.Retracted {
					r.Body = co.Body
					break
				}
			}
		}
	case "comment":
		co, ok := state.Comments[id]
		if !ok || state.Threads[co.Thread].Space != space {
			return r, "", fmt.Errorf("评论不可用")
		}
		r.Target = id
		r.Body = co.Body
		r.ExpectedRevision = co.Revision
		cmd = "comment.edit"
	case "thread":
		if len(parts) != 3 {
			return r, "", fmt.Errorf("讨论锚点缺失")
		}
		cmd = "thread.create"
		r.Kind = id
		r.Target = parts[2]
		if id == "commit" {
			r.OID = parts[2]
		}
	default:
		return r, "", fmt.Errorf("草稿类型无效")
	}
	if d, ok := state.Drafts[r.DraftID]; ok {
		r.Anchor = d.Anchor
		r.Title = d.Title
		r.Body = d.Body
		r.ExpectedRevision = d.BaseRevision
	}
	return r, cmd, nil
}
func (a *App) collaborationModel(s *session, p *page, compact bool, override *collaboration.Anchor, locales ...string) collaborationui.Model {
	t := localeText(locales)
	todo := p.todoListValue()
	m := collaborationui.Model{NoRowHover: a.prefs.NoListHover("todo"), Scroll: todo.Scroll, ListScroll: todo.ListScroll, Scene: p.id + "/collaboration", Repository: a.repositoryCommandKey(s), Page: p.id, Compact: compact, Collapsed: cloneFlags(p.collaboration.Collapsed), Selected: todo.Selected, Thread: p.collaboration.Thread, Query: todo.Query, Filter: todo.Filter, Editing: commentEditorTarget(p.collaboration.Editing), Error: t(a.collaboration.err)}
	m.DetailsHidden = !compact && p.kind == pagekind.Todo && p.info.Hidden()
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
	var locations map[string]workingcommentread.Location
	overview := false
	if compact && override == nil && p.kind == pagekind.Working {
		m.WorkingHistory, m.HistoryOpen = true, p.collaboration.HistoryOpen
		overview = anchor.Kind == "working" && anchor.Source == "all"
		if overview {
			m.WorkingOrigins = map[string]string{}
		}
		locations = a.currentWorkingCommentRows(s, p)
		if locations != nil {
			m.WorkingLocationRevision = p.workingCommentLocations.revision
		}
		for _, th := range projection.discussionIndex().threads {
			if !isWorkingComment(th.Anchor) || th.Anchor.Worktree != "" && th.Anchor.Worktree != p.repo.Location() {
				continue
			}
			row := locations[th.ID]
			if row.Status == "pending" || row.Status == "" {
				m.HistoryPending++
				continue
			}
			if row.Status != "history" && row.Status != "legacy" {
				continue
			}
			m.HistoryCount++
			if !m.HistoryOpen {
				continue
			}
			root := state.Comments[th.Root]
			title, _, _ := strings.Cut(root.Body, "\n")
			if root.Retracted {
				title = t("评论已撤回")
			}
			if title == "" {
				title = t("工作区评论")
			}
			history := collaborationview.HistoricalThread{ID: th.ID, Title: title, Location: workingCommentOrigin(th.Anchor, t), Reason: t(row.Reason), Revision: th.Revision, Open: p.collaboration.HistoryThread == th.ID, Confirm: p.collaboration.HistoryConfirm == th.ID && p.collaboration.HistoryConfirmRevision == th.Revision, DeleteAllowed: true}
			comments := projection.appendDiscussionComments(nil, th)
			history.Replies = max(0, len(comments)-1)
			if history.Open {
				sort.Slice(comments, func(i, j int) bool {
					if comments[i].Created != comments[j].Created {
						return comments[i].Created < comments[j].Created
					}
					return comments[i].ID < comments[j].ID
				})
				history.Comments = comments
			}
			for _, draft := range state.Drafts {
				if collaboration.DraftBelongsToThread(state, draft, th.ID) {
					history.DeleteAllowed = false
					break
				}
			}
			m.History = append(m.History, history)
		}
		sort.Slice(m.History, func(i, j int) bool { return m.History[i].ID < m.History[j].ID })
	}
	if space == "" {
		m.Error = t("仓库尚未登记")
	}
	m.Tag, m.Branch = todo.Tag, todo.Branch
	if p.todo != nil {
		m.Split = a.tabLayouts[p.kind].PaneSplit
	}
	for _, ref := range s.refs {
		if !compact && ref.IsCommit() && !strings.HasSuffix(ref.Name, "/HEAD") {
			m.References = append(m.References, ref.Name)
		}
	}
	m.PanelKey = "todo:" + m.Selected
	if compact {
		m.PanelKey = anchorEditor(anchor)
	}
	if compact {
		m.ScrollKey = m.PanelKey
		m.Scroll = p.collaboration.Positions[m.ScrollKey]
	}
	m.VirtualDiscussion = !compact && p.kind == pagekind.Todo || compact &&
		(override == nil && windowedWholeDiscussion(anchor) || override != nil && anchor.Kind == "line")
	if m.VirtualDiscussion {
		m.DiscussionGeneration = projection.generation
		m.DiscussionReading = collaboration.DiscussionPosition(p.collaboration.DiscussionReading[m.PanelKey])
	}

	m.Expanded = p.collaboration.Expanded[m.PanelKey]
	if compact && override == nil {
		m.Expanded = p.collaboration.Open
	}
	indexKey := ""
	if !compact && m.Branch != "" {
		indexKey = a.collaborationIndexKeyForProjection(s, p, projection)
	}
	key := collaborationListKey{projection.generation, todo.listQuery(), m.Filter, m.Tag, m.Selected, m.Thread, m.Branch, indexKey + "/" + p.collaborationIndex.key, p.collaborationIndex.ready, p.collaborationIndex.err, m.Expanded}
	if !compact && p.collaborationList.projection == projection && p.collaborationList.key == key {
		copyCollaborationList(&m, p.collaborationList.model)
	} else {
		entries := []collaboration.Entry{}
		if !compact {
			entries = projection.listEntries()
		}
		m.Entries = []collaboration.Entry{}
		if !compact {
			m.Entries, m.FilterNotice = p.todoListRows(projection, todo, indexKey)
		}
		for _, entry := range entries {
			if entry.ID == m.Selected {
				copy := entry
				m.SelectedEntry = &copy
			}
		}
		m.TodoTitles = map[string]string{}
		for _, t := range state.Todos {
			if compact {
				break
			}
			if t.Space != space {
				continue
			}
			m.TodoTitles[t.ID] = t.Title
			if !compact && t.ID == m.Selected {
				selected := t
				selected.ThreadIDs = slices.Clone(t.ThreadIDs)
				selected.Items = nil
				m.SelectedTodo = &selected
				m.TodoReferences = todoReferenceValues(state, t)
				if !t.Archived && (t.Type == collaboration.TodoComposite || len(t.Items) > 0) && len(t.Items) < collaboration.MaxTodoItems {
					for _, entry := range entries {
						if entry.ID != t.ID && entry.PublicNumber != 0 {
							m.ReferenceChoices = append(m.ReferenceChoices, collaborationview.ReferenceChoice{ID: entry.ID, Number: entry.PublicNumber, Title: entry.Title})
						}
					}
				}
				if !t.Archived {
					m.NewTarget = "thread:todo:" + t.ID
				}
			}
			match := !t.Archived && ((m.Filter == "" || m.Filter == "open") && t.Status != "done" || m.Filter == "all" || m.Filter == t.Status) || m.Filter == "archived" && t.Archived
			if !compact && match && strings.Contains(strings.ToLower(t.Title+" "+t.Body), strings.ToLower(m.Query)) {
				t.ThreadIDs = slices.Clone(t.ThreadIDs)
				t.Items = nil
				m.Todos = append(m.Todos, t)
			}
		}
		sort.Slice(m.Todos, func(i, j int) bool {
			if m.Todos[i].Updated == m.Todos[j].Updated {
				return m.Todos[i].ID < m.Todos[j].ID
			}
			return m.Todos[i].Updated > m.Todos[j].Updated
		})
		discussions := projection.discussionIndex()
		threads := discussions.threads
		if compact && !overview {
			k, valid := collaborationAnchorIndexKey(anchor)
			threads = nil
			if valid {
				threads = discussions.anchors[k]
			}
		}
		for _, th := range threads {
			if th.Space != space {
				continue
			}
			match := compact && sameCollaborationAnchor(th.Anchor, anchor)
			if m.WorkingHistory {
				status := locations[th.ID].Status
				if status == "history" || status == "legacy" {
					continue
				}
				if overview && isWorkingComment(th.Anchor) && th.Anchor.Worktree == p.repo.Location() {
					if !match {
						m.WorkingOrigins[th.ID] = workingCommentOrigin(th.Anchor, t)
					}
					match = true
				}
			}
			if !compact {
				match = th.Anchor.Kind == "todo" && th.Anchor.Todo == m.Selected
				for _, id := range th.TodoIDs {
					match = match || id == m.Selected
				}
				match = match || th.ID == m.Thread || "thread:"+th.ID == m.Selected
			}
			if match {
				th.Anchor.Patch = ""
				th.TodoIDs = slices.Clone(th.TodoIDs)
				m.Threads = append(m.Threads, th)
				if compact && m.Expanded {
					for _, id := range th.TodoIDs {
						if todo, ok := state.Todos[id]; ok {
							m.TodoTitles[id] = todo.Title
						}
					}
				}
				if m.Expanded {
					m.Comments = projection.appendDiscussionComments(m.Comments, th)
				}
			}
		}
		sort.Slice(m.Threads, func(i, j int) bool {
			if m.Threads[i].Created == m.Threads[j].Created {
				return m.Threads[i].ID < m.Threads[j].ID
			}
			return m.Threads[i].Created < m.Threads[j].Created
		})
		sort.Slice(m.Comments, func(i, j int) bool {
			if m.Comments[i].Created == m.Comments[j].Created {
				return m.Comments[i].ID < m.Comments[j].ID
			}
			return m.Comments[i].Created < m.Comments[j].Created
		})
		if !compact {
			cached := collaborationui.Model{}
			copyCollaborationList(&cached, m)
			p.collaborationList = collaborationListCache{projection: projection, key: key, model: cached, builds: p.collaborationList.builds + 1}
		}
	}
	for _, d := range state.Drafts {
		if d.Space == space {
			target, _, err := collaborationDraftTarget(state, d)
			if compact && (d.Page != p.id || err != nil || !sameCollaborationAnchor(target, anchor)) {
				continue
			}
			d.Anchor.Patch = ""
			m.Drafts = append(m.Drafts, d)
		}
	}
	sort.Slice(m.Drafts, func(i, j int) bool { return m.Drafts[i].Updated > m.Drafts[j].Updated })
	if compact {
		m.NewTarget = anchorEditor(anchor)
		m.Label = t(collaboration.AnchorTag(anchor.Kind))
		if overview {
			m.Label = t("工作区评论 · 所有范围")
		}
	}
	editing := m.Editing
	if compact && !collaborationEditorMatchesAnchor(state, editing, anchor) {
		editing = ""
	}

	if editing != "" {
		r, cmd, e := collaborationDraft(state, space, p.id, editing)
		if e != nil {
			m.Label = t(e.Error())
			m.Editing = ""
		} else {
			_, m.Unsaved = a.collaboration.pending[r.DraftID]
			m.Draft = r
			m.Draft.Anchor.Patch = ""
			if d, ok := state.Drafts[r.DraftID]; ok && d.Recovered && !compact {
				m.Recovered = true
				target, _, _ := collaborationDraftTarget(state, d)
				m.RecoveryLabel = t("恢复草稿") + " · " + t(collaboration.AnchorTag(target.Kind)) + " · " + a.short(target.OID)
				if target.Path != "" {
					m.RecoveryLabel += fmt.Sprintf(" · %s L%d", target.Path, target.Line)
				}
				if isWorkingComment(target) {
					m.RecoveryLabel += " · " + t("原目标须重新核对；正文仍可复制")
				}
			}
			probe := state
			probe.Drafts = nil
			fresh, _, _ := collaborationDraft(probe, space, p.id, editing)
			m.Conflict = fresh.ExpectedRevision != r.ExpectedRevision && cmd != "comment.reply"
			if m.Recovered && m.Conflict {
				m.RecoveryCurrent = strings.TrimSpace(fresh.Title + "\n" + fresh.Body)
			}
			m.Publish = cmd
			m.MentionAuthors = a.cliMentionAuthors(space)
			if m.Recovered && isWorkingComment(m.Draft.Anchor) && cmd == "thread.create" {
				m.LocationUnavailable = true
			}
			m.EditorLabel = t(collaborationTitle(cmd))
			if r.Parent != "" {
				parent := state.Comments[r.Parent]
				body := []rune(parent.Body)
				if parent.Retracted {
					body = []rune(t("评论已撤回"))
				}
				if len(body) > 60 {
					body = append(body[:60], '…')
				}
				m.EditorLabel += " · " + m.CommentAuthor(parent) + "：" + string(body)
			}
			if r.OID != "" {
				m.EditorLabel += " · " + a.short(r.OID)
			}
		}
	}
	for i := range m.Entries {
		m.Entries[i].Anchor.Patch = ""
	}
	for i := range m.Todos {
		m.Todos[i].Anchor.Patch = ""
	}
	if m.SelectedEntry != nil {
		m.SelectedEntry.Anchor.Patch = ""
	}
	if m.SelectedTodo != nil {
		m.SelectedTodo.Anchor.Patch = ""
		m.SelectedTodo.Items = nil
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
			a.error = "草稿已更新，请核对当前内容后重试"
			break
		}
		if id == "collaboration.view" && request.Kind == "edit" && (request.Target == "drafts" || request.Target == "grants") {
			a.invokeCommand("settings.open", "button", cmdexec.Args{Target: request.Target})
			continue
		}
		if action.ID == "todo.open" || action.ID == "comment.locate" || action.ID == "todo.item.open" {
			args := cmdexec.Args{Target: request.Target, Source: request.Source, Revision: fmt.Sprint(request.ExpectedRevision)}
			if action.ID != "todo.item.open" {
				args.Source, args.Revision = "", ""
			}
			a.invokePageCommand(id, "button", mount.owner, mount.page, args)
			continue
		}
		if id == "clipboard.copy" {
			a.invokePageCommand(id, "button", mount.owner, mount.page, cmdexec.Args{Kind: request.Kind, Target: request.Target})
			continue
		}
		if result := a.submitCollaboration(id, request); result.Error != nil {
			a.error = result.Error.Message
			break
		}
	}
}

func collaborationEditorMatches(s collaboration.State, editing, oid string) bool {
	if strings.HasPrefix(editing, "thread:commit:") {
		return strings.TrimPrefix(editing, "thread:commit:") == oid
	}
	parts := strings.SplitN(editing, ":", 2)
	if len(parts) != 2 {
		return false
	}
	id := parts[1]
	if parts[0] == "comment" || parts[0] == "reply-to" {
		id = s.Comments[id].Thread
	}
	t, ok := s.Threads[id]
	return ok && t.Anchor.Kind == "commit" && t.Anchor.OID == oid
}

// Day precision keeps detached rendering stable between frames.
func localDayMillis() int64 {
	now := time.Now()
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, now.Location()).UnixMilli()
}
