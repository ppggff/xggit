package discussion

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
)

// RenderInput combines one immutable panel and the currently displayed
// content. Derived caches key off the content generation and list filters.
type RenderInput struct {
	Notes            State
	Kind             pagekind.Kind
	Worktree         string
	Refs             []gitread.Ref
	Anchor           collaboration.Anchor
	Inline           bool
	Split            float32
	Local            Local
	Index            BranchIndex
	IndexKey         string
	Locations        WorkingRows
	LocationRevision uint64
	HashLength       int
}

// Render fills a fresh, caller-owned panel. No pointer to the panel is
// retained. The list cache continues to store its own detached values.
func (projection *Projection) Render(m *collaborationview.Model, published Published, input *RenderInput, list *ListCache, rows *RowsCache, t func(string) string) {
	state := published.state
	todo, anchor, compact, space := input.Notes.List(), input.Anchor, m.Compact, projection.space
	short := func(id string) string { return id[:min(len(id), input.HashLength)] }
	locations := input.Locations.byID
	overview := false
	if input.NeedsLocations(compact) {
		m.WorkingHistory, m.HistoryOpen = true, input.Notes.HistoryOpen()
		overview = anchor.Kind == "working" && anchor.Source == "all"
		if overview {
			m.WorkingOrigins = map[string]string{}
		}

		if locations != nil {
			m.WorkingLocationRevision = input.LocationRevision
		}
		for _, th := range projection.discussionIndex().threads {
			if !Working(th.Anchor) || th.Anchor.Worktree != "" && th.Anchor.Worktree != input.Worktree {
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
			history := collaborationview.HistoricalThread{ID: th.ID, Title: title, Location: Origin(th.Anchor, t), Reason: t(row.Reason), Revision: th.Revision, Open: input.Notes.HistoryThread() == th.ID, Confirm: input.Notes.HistoryConfirm() == th.ID && input.Notes.HistoryConfirmRevision() == th.Revision, DeleteAllowed: true}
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
	if input.Notes.HasList() {
		m.Split = input.Split
	}
	for _, ref := range input.Refs {
		if !compact && ref.IsCommit() && !strings.HasSuffix(ref.Name, "/HEAD") {
			m.References = append(m.References, ref.Name)
		}
	}
	m.PanelKey = "todo:" + m.Selected
	if compact {
		m.PanelKey = collaboration.AnchorEditor(anchor)
	}
	if compact {
		m.ScrollKey = m.PanelKey
		m.Scroll = input.Notes.Position(m.ScrollKey)
	}
	m.VirtualDiscussion = !compact && input.Kind == pagekind.Todo || compact &&
		(!input.Inline && Windowed(anchor) || input.Inline && anchor.Kind == "line")
	if m.VirtualDiscussion {
		m.DiscussionGeneration = projection.generation
		m.DiscussionReading = collaboration.DiscussionPosition(input.Notes.Reading(m.PanelKey))
	}

	m.Expanded = input.Notes.Expanded(m.PanelKey)
	if compact && !input.Inline {
		m.Expanded = input.Notes.Open()
	}
	indexKey := input.IndexKey
	key := listKey{projection.generation, todo.ListQuery(), m.Filter, m.Tag, m.Selected, m.Thread, m.Branch, indexKey + "/" + input.Index.key, input.Index.ready, input.Index.err, m.Expanded}
	if !compact && list.projection == projection && list.key == key {
		copyCollaborationList(m, &list.model)
	} else {
		entries := []collaboration.Entry{}
		if !compact {
			entries = projection.listEntries()
		}
		m.Entries = []collaboration.Entry{}
		if !compact {
			m.Entries, m.FilterNotice = rows.Filtered(projection, todo, input.Index, indexKey)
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
				m.TodoReferences = References(state, t)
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
			k, valid := AnchorKey(anchor)
			threads = nil
			if valid {
				threads = discussions.anchors[k]
			}
		}
		for _, th := range threads {
			if th.Space != space {
				continue
			}
			match := compact && SameAnchor(th.Anchor, anchor)
			if m.WorkingHistory {
				status := locations[th.ID].Status
				if status == "history" || status == "legacy" {
					continue
				}
				if overview && Working(th.Anchor) && th.Anchor.Worktree == input.Worktree {
					if !match {
						m.WorkingOrigins[th.ID] = Origin(th.Anchor, t)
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
			cached := collaborationview.Model{}
			copyCollaborationList(&cached, m)
			*list = ListCache{projection: projection, key: key, model: cached, builds: list.builds + 1}
		}
	}
	for _, d := range state.Drafts {
		if d.Space == space {
			target, _, err := DraftTarget(state, d)
			if compact && (d.Page != m.Page || err != nil || !SameAnchor(target, anchor)) {
				continue
			}
			d.Anchor.Patch = ""
			m.Drafts = append(m.Drafts, d)
		}
	}
	sort.Slice(m.Drafts, func(i, j int) bool { return m.Drafts[i].Updated > m.Drafts[j].Updated })
	if compact {
		m.NewTarget = collaboration.AnchorEditor(anchor)
		m.Label = t(collaboration.AnchorTag(anchor.Kind))
		if overview {
			m.Label = t("工作区评论 · 所有范围")
		}
	}
	editing := m.Editing
	if compact && !MatchesAnchor(state, editing, anchor) {
		editing = ""
	}

	if editing != "" {
		r, cmd, e := DraftRequest(state, space, m.Page, editing)
		if e != nil {
			m.Label = t(e.Error())
			m.Editing = ""
		} else {
			_, m.Unsaved = input.Local.Pending(r.DraftID)
			m.Draft = r
			m.Draft.Anchor.Patch = ""
			if d, ok := state.Drafts[r.DraftID]; ok && d.Recovered && !compact {
				m.Recovered = true
				target, _, _ := DraftTarget(state, d)
				m.RecoveryLabel = t("恢复草稿") + " · " + t(collaboration.AnchorTag(target.Kind)) + " · " + short(target.OID)
				if target.Path != "" {
					m.RecoveryLabel += fmt.Sprintf(" · %s L%d", target.Path, target.Line)
				}
				if Working(target) {
					m.RecoveryLabel += " · " + t("原目标须重新核对；正文仍可复制")
				}
			}
			probe := state
			probe.Drafts = nil
			fresh, _, _ := DraftRequest(probe, space, m.Page, editing)
			m.Conflict = fresh.ExpectedRevision != r.ExpectedRevision && cmd != "comment.reply"
			if m.Recovered && m.Conflict {
				m.RecoveryCurrent = strings.TrimSpace(fresh.Title + "\n" + fresh.Body)
			}
			m.Publish = cmd

			if m.Recovered && Working(m.Draft.Anchor) && cmd == "thread.create" {
				m.LocationUnavailable = true
			}
			m.EditorLabel = t(EditorLabel(cmd))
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
				m.EditorLabel += " · " + short(r.OID)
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
}

func LocalDayMillis(now time.Time) int64 {
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, now.Location()).UnixMilli()
}

type PanelContext struct {
	Page, Repository, Failure           string
	Compact, Hidden, NoHover, Available bool
	Labels                              map[string]string
}

func (in *RenderInput) Panel(v PanelContext, t func(string) string) collaborationview.Model {
	todo := in.Notes.List()
	m := collaborationview.Model{
		Repository: v.Repository, Page: v.Page, Scene: v.Page + "/collaboration",
		NoRowHover: v.NoHover, Compact: v.Compact, Labels: v.Labels, Error: t(v.Failure),
		DetailsHidden: !v.Compact && in.Kind == pagekind.Todo && v.Hidden,
		Scroll:        todo.Scroll, ListScroll: todo.ListScroll, Selected: todo.Selected, Query: todo.Query, Filter: todo.Filter,
		Collapsed: in.Notes.VisibleCollapsed(), Thread: in.Notes.Thread(), Editing: EditorTarget(in.Notes.Editing()),
	}
	if !v.Available && m.Error == "" {
		m.Error = t("协作存储不可用")
	}
	return m
}
func (in *RenderInput) NeedsLocations(compact bool) bool {
	return compact && !in.Inline && in.Kind == pagekind.Working
}
func (in *RenderInput) NeedsIndex(compact bool) bool { return !compact && in.Notes.List().Branch != "" }

// SelectAnchor preserves the anchor of a draft in the panel unless a
// caller is drawing a specific inline thread.
func (in *RenderInput) SelectAnchor(displayed collaboration.Anchor, inline *collaboration.Anchor) {
	in.Inline = inline != nil
	in.Anchor = displayed
	if in.Inline {
		in.Anchor = *inline
	}
}

// Only a model with a publishing control needs a list of mentionable authors.
// Retain the public number and label, never a CLI identity or permission.
func MentionAuthors(publish string, authors func() []collaboration.CLIAuthorIdentity) []collaborationview.MentionAuthor {
	if publish == "" {
		return nil
	}
	list := authors()
	if len(list) == 0 {
		return nil
	}
	mentions := make([]collaborationview.MentionAuthor, 0, len(list))
	for _, author := range list {
		mentions = append(mentions, collaborationview.MentionAuthor{Number: author.Number, Name: author.DisplayName})
	}
	return mentions
}
