package app

import (
	"fmt"
	"sort"
	"strings"

	"xggit/internal/collaboration"
	"xggit/internal/collaborationui"
	"xggit/internal/collaborationview"
	"xggit/internal/feature/discussion"
	"xggit/internal/historyread"
)

// The pre-cache projection is a differential oracle for the supported UI.
func (a *App) legacyCollaborationModel(s *session, p *page, compact bool, override *collaboration.Anchor) collaborationui.Model {
	todo := p.todoListValue()
	m := collaborationui.Model{Scroll: todo.Scroll, ListScroll: todo.ListScroll, Scene: p.ID() + "/collaboration", Repository: a.repositoryCommandKey(s), Page: p.ID(), Compact: compact, Collapsed: p.notes.VisibleCollapsed(), Selected: todo.Selected, Thread: p.notes.Thread(), Query: todo.Query, Filter: todo.Filter, Editing: discussion.EditorTarget(p.notes.Editing()), Error: a.collaboration.err}
	if a.collaboration.store == nil {
		if m.Error == "" {
			m.Error = "协作存储不可用"
		}
		return m
	}
	anchor := collaborationAnchor(p)
	if fixed, err := discussion.ParseAnchor(p.notes.Editing()); err == nil && fixed.Kind == "working" && a.retainWorkingDraftAnchor(s, p, fixed) {
		anchor = fixed
	}
	if override != nil {
		anchor = *override
	}
	space := a.collaborationSpace(s)
	state := a.collaboration.store.NumberedSnapshot()
	for id, d := range a.collaboration.local.Drafts() {
		state.Drafts[id] = d
	}
	if space == "" {
		m.Error = "仓库尚未登记"
	}
	m.Tag, m.Branch, m.Split = todo.Tag, todo.Branch, a.tabLayouts[p.Kind()].PaneSplit
	for _, ref := range s.refs {
		if !compact && ref.IsCommit() && !strings.HasSuffix(ref.Name, "/HEAD") {
			m.References = append(m.References, ref.Name)
		}
	}
	entries := []collaboration.Entry{}
	if !compact {
		entries = collaboration.Entries(state, space)
	}
	m.Entries = collaboration.FilterEntries(entries, m.Query, m.Filter, m.Tag)
	if !compact && m.Branch != "" {
		cache := p.collaborationIndex
		if !cache.Ready() || cache.Key() != a.collaborationIndexKeyForProjection(s, p, nil) {
			m.Entries = []collaboration.Entry{}
			m.FilterNotice = "正在检查分支归属…"
			if cache.Issue() != "" {
				m.FilterNotice = cache.Issue() + "；请刷新重试"
			}
		} else {
			filtered := []collaboration.Entry{}
			for _, entry := range m.Entries {
				if entry.Kind == "todo" || cache.Matches(entry.Anchor.OID) {
					filtered = append(filtered, entry)
				}
			}
			m.Entries = filtered
			m.FilterNotice = cache.Issue()
		}
	}
	for _, entry := range entries {
		if entry.ID == m.Selected {
			copy := entry
			m.SelectedEntry = &copy
		}
	}
	m.PanelKey = "todo:" + m.Selected
	if compact {
		m.PanelKey = anchorEditor(anchor)
	}
	if compact {
		m.ScrollKey = m.PanelKey
		m.Scroll = p.notes.Position(m.ScrollKey)
	}
	m.VirtualDiscussion = !compact && p.Kind() == "todo" || compact &&
		(override != nil && anchor.Kind == "line" || override == nil &&
			(anchor.Kind == "commit" || anchor.Kind == "comparison" && historyread.FixedRevision(anchor.Old) && historyread.FixedRevision(anchor.New) ||
				anchor.Kind == "working" && anchor.Snapshot != "" && historyread.FixedRevision(anchor.OID)))
	if m.VirtualDiscussion {
		_, projection := a.collaborationViewState(s)
		m.DiscussionGeneration = projection.Generation()
		m.DiscussionReading = collaboration.DiscussionPosition(p.notes.Reading(m.PanelKey))
	}

	m.Expanded = p.notes.Expanded(m.PanelKey)
	if compact && override == nil {
		m.Expanded = p.notes.Open()
	}
	m.TodoTitles = map[string]string{}
	for _, t := range state.Todos {
		if t.Space != space {
			continue
		}
		m.TodoTitles[t.ID] = t.Title
		if !compact && t.ID == m.Selected {
			selected := t
			m.SelectedTodo = &selected
			if !t.Archived {
				m.NewTarget = "thread:todo:" + t.ID
			}
		}
		match := !t.Archived && ((m.Filter == "" || m.Filter == "open") && t.Status != "done" || m.Filter == "all" || m.Filter == t.Status) || m.Filter == "archived" && t.Archived
		if !compact && match && strings.Contains(strings.ToLower(t.Title+" "+t.Body), strings.ToLower(m.Query)) {
			m.Todos = append(m.Todos, t)
		}
	}
	sort.Slice(m.Todos, func(i, j int) bool {
		if m.Todos[i].Updated == m.Todos[j].Updated {
			return m.Todos[i].ID < m.Todos[j].ID
		}
		return m.Todos[i].Updated > m.Todos[j].Updated
	})
	for _, th := range state.Threads {
		if th.Space != space {
			continue
		}
		currentAnchor := anchor
		match := compact && discussion.SameAnchor(th.Anchor, currentAnchor)
		if !compact {
			match = th.Anchor.Kind == "todo" && th.Anchor.Todo == m.Selected
			for _, id := range th.TodoIDs {
				match = match || id == m.Selected
			}
			match = match || th.ID == m.Thread || "thread:"+th.ID == m.Selected
		}
		if match {
			th.Root = collaboration.RootComment(state, th.ID)
			th.Anchor.Patch = ""
			m.Threads = append(m.Threads, th)
			for _, co := range state.Comments {
				if co.Thread == th.ID {
					if co.Parent == "" && co.ID != th.Root {
						co.Parent = th.Root
					}
					co.History = nil
					m.Comments = append(m.Comments, co)
				}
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
	for _, d := range state.Drafts {
		if d.Space == space {
			target, _, err := discussion.DraftTarget(state, d)
			if compact && (d.Page != p.ID() || err != nil || !discussion.SameAnchor(target, anchor)) {
				continue
			}
			d.Anchor.Patch = ""
			m.Drafts = append(m.Drafts, d)
		}
	}
	sort.Slice(m.Drafts, func(i, j int) bool { return m.Drafts[i].Updated > m.Drafts[j].Updated })
	if compact {
		m.NewTarget = anchorEditor(anchor)
		m.Label = collaboration.AnchorTag(anchor.Kind)
	}
	editing := m.Editing
	if compact && !discussion.MatchesAnchor(state, editing, anchor) {
		editing = ""
	}

	if editing != "" {
		r, cmd, e := discussion.DraftRequest(state, space, p.ID(), editing)
		if e != nil {
			m.Label = e.Error()
			m.Editing = ""
		} else {
			_, m.Unsaved = a.collaboration.local.Pending(r.DraftID)
			m.Draft = r
			m.Draft.Anchor.Patch = ""
			if d, ok := state.Drafts[r.DraftID]; ok && d.Recovered && !compact {
				m.Recovered = true
				target, _, _ := discussion.DraftTarget(state, d)
				m.RecoveryLabel = "恢复草稿 · " + collaboration.AnchorTag(target.Kind) + " · " + a.short(target.OID)
				if target.Path != "" {
					m.RecoveryLabel += fmt.Sprintf(" · %s L%d", target.Path, target.Line)
				}
				if target.Snapshot != "" {
					m.RecoveryLabel += " · 发布到保存时的快照，不是当前工作区"
				}
			}
			probe := collaboration.Clone(state)
			delete(probe.Drafts, r.DraftID)
			fresh, _, _ := discussion.DraftRequest(probe, space, p.ID(), editing)
			m.Conflict = fresh.ExpectedRevision != r.ExpectedRevision && cmd != "comment.reply"
			if m.Recovered && m.Conflict {
				m.RecoveryCurrent = strings.TrimSpace(fresh.Title + "\n" + fresh.Body)
			}
			m.Publish = cmd
			for _, author := range a.collaboration.store.MentionableAuthors(space) {
				m.MentionAuthors = append(m.MentionAuthors, collaborationview.MentionAuthor{Number: author.Number, Name: author.DisplayName})
			}
			m.EditorLabel = discussion.EditorLabel(cmd)
			if r.Parent != "" {
				parent := state.Comments[r.Parent]
				body := []rune(parent.Body)
				if parent.Retracted {
					body = []rune("评论已撤回")
				}
				if len(body) > 60 {
					body = append(body[:60], '…')
				}
				m.EditorLabel += " · " + parent.Actor.Name + "：" + string(body)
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
	}
	return m
}
