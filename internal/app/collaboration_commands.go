package app

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
	viewstate "xggit/internal/viewstate"
	"xggit/internal/workingcommentread"
	"xggit/internal/workspacesnapshot"
)

type collaborationView struct {
	Find                                     workspacesnapshot.AppListFind `json:",omitzero"`
	FindReveal                               uint64                        `json:"-"`
	HistoryOpen                              bool                          `json:"-"`
	HistoryThread, HistoryConfirm            string                        `json:"-"`
	HistoryConfirmRevision                   uint64                        `json:"-"`
	Tag, Branch                              string
	Split                                    float32
	Expanded                                 map[string]bool
	Positions                                map[string]float32
	DiscussionReading                        map[string]workspacesnapshot.AppDiscussionPosition `json:",omitempty"`
	Collapsed                                map[string]bool
	Open                                     bool
	Selected, Thread, Query, Filter, Editing string
	Scroll, ListScroll                       float32
}

func (v *collaborationView) selectEntry(target string) {
	v.Selected = target
	v.Editing = ""
	v.Thread = ""
}

type collaborationRuntime struct {
	cached          collaboration.State
	pending         map[string]collaboration.Draft
	store           *collaboration.Store
	err             string
	secretClient    string
	secret          string
	actor           *collaboration.Actor
	statusAllowed   bool
	cliPublication  bool
	cliSourceRef    string
	cliCompositeKey string
}
type collaborationIntent struct {
	store             *collaboration.Store
	changed           bool
	recovered         bool
	verified          bool
	request           collaboration.Request
	local             bool
	data              any
	before, next      collaboration.State
	result            collaboration.Result
	owner             *session
	page              *page
	view              *collaborationView
	secret            string
	id                string
	managementSection string
}

func collaborationOf(e *cmdexec.Execution) *collaborationIntent {
	return cmdexec.ValueOf[collaborationIntent](e)
}

func (a *App) loadCollaboration() {
	if prefPath() == "" || a.resume != nil && a.resume.blocked {
		a.collaboration.err = "会话存储不可用"
		return
	}
	if a.collaboration.store != nil {
		return
	}
	a.collaboration.store, a.collaboration.err = nil, ""
	s, e := collaboration.Open(filepath.Dir(prefPath()))
	if e != nil {
		a.collaboration.err = e.Error()
	} else {
		a.collaboration.store = s
	}
}
func (a *App) collaborationSpace(s *session) string {
	if ref, ok := a.catalogRefForSession(s); ok {
		return ref.EntryID
	}
	return ""
}
func collaborationWriteIDs() []string {
	return []string{"todo.create", "todo.update", "todo.status", "todo.archive", "todo.restore", "todo.create-from-thread", "thread.create", "thread.resolve", "thread.reopen", "thread.delete", "comment.reply", "comment.edit", "comment.retract", "comment.restore", "collaboration.draft", "collaboration.draft.discard", "collaboration.view", "collaboration.grant", "collaboration.revoke", "collaboration.client", "collaboration.management"}
}
func (a *App) collaborationOwner(repository, pageID string) (*session, *page, error) {
	if repository == "" {
		return nil, nil, fmt.Errorf("缺少仓库身份")
	}
	for _, s := range a.sessions.All() {
		if repository == a.repositoryCommandKey(s) || repository == a.collaborationSpace(s) || repository == s.repo.Identity() {
			p := s.current()
			if pageID != "" {
				p = nil
				for _, q := range s.pages.All() {
					if q.id == pageID {
						p = q
						break
					}
				}
			}
			if p == nil {
				continue
			}
			return s, p, nil
		}
	}
	return nil, nil, fmt.Errorf("请提供已打开的仓库身份")
}
func (a *App) resolveCollaboration(id string, r collaboration.Request) (*collaborationIntent, error) {
	originalRequest := r
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if a.collaboration.store == nil {
		return nil, fmt.Errorf("协作存储不可用：%s", a.collaboration.err)
	}
	if id == "collaboration.client" || id == "collaboration.management" || id == "collaboration.draft.discard" && r.Kind == "management" {
		return a.resolveCollaborationManagement(id, r)
	}
	actor := collaboration.Actor{ID: "local-user", Name: "你", Kind: "user"}
	allowed := true
	if a.collaboration.actor != nil {
		actor = *a.collaboration.actor
		allowed = a.collaboration.statusAllowed
		if strings.HasPrefix(id, "collaboration.") || id == "thread.delete" {
			return nil, fmt.Errorf("外部客户端不可操作用户页面、草稿或授权")
		}
	}
	if a.collaboration.cliPublication {
		r.CLISourceRef = a.collaboration.cliSourceRef
		r.CLICompositeKey = a.collaboration.cliCompositeKey
		return a.resolveCLIPublication(id, r, actor)
	}
	if r.CLICompositeKey != "" || a.collaboration.actor != nil && r.MarkNumber != 0 {
		return nil, fmt.Errorf("组合来源缺少已核验的入口")
	}
	for _, edit := range r.ItemChanges {
		if item := edit.Item; item.Source != (collaboration.TodoSource{}) || item.Excerpt != "" ||
			item.SourceMark != 0 || item.ProposedBy != (collaboration.Actor{}) {
			return nil, fmt.Errorf("代码来源只能从已核验的引用或标记保存")
		}
	}
	// A content-only Todo update can be addressed by its catalog space and
	// object revision. An explicit page or draft still requires that live owner.
	if id == "todo.update" && a.collaboration.actor == nil && r.Repository != "" && r.Page == "" && r.DraftID == "" && a.catalog.Store() != nil {
		ref, ok := a.catalog.Store().Snapshot().Resolve(r.Repository)
		if !ok {
			return nil, fmt.Errorf("仓库尚未登记")
		}
		r.Repository = ref.EntryID
		store := a.collaboration.store
		before := store.Context([]string{r.Target}, nil)
		v := &collaborationIntent{store: store, before: before, request: r, id: id, local: true}
		var err error
		v.next, v.result, v.changed, err = store.Prepare(before.Revision, id, r, actor, allowed)
		return v, err
	}
	s, p, e := a.collaborationOwner(r.Repository, r.Page)
	if e != nil {
		return nil, e
	}
	space := a.collaborationSpace(s)
	if space == "" {
		return nil, fmt.Errorf("仓库尚未登记")
	}
	r.Repository = space
	if r.MarkNumber != 0 {
		item, err := a.resolveNativeMarkSave(s, p, id, r)
		if err != nil {
			return nil, err
		}
		r.ItemChanges = []collaboration.TodoItemChange{{Action: "add", Item: item}}
		r.MarkNumber, r.ViewToken = 0, ""
	}
	if id == "todo.update" && strings.HasPrefix(r.Kind, "item-note:") {
		parts := strings.SplitN(r.Kind, ":", 3)
		if len(parts) != 3 || parts[1] != r.Target || p.collaboration.Editing != r.Kind ||
			r.DraftID != p.id+"/"+r.Kind || len(r.ItemChanges) != 0 {
			return nil, fmt.Errorf("引用说明不属于当前草稿")
		}
		r.ItemChanges = []collaboration.TodoItemChange{{Action: "note", ID: parts[2], Note: r.Body}}
	}
	if id == "collaboration.draft" {
		if input, ok := a.captureCollaborationInput(s, p); ok && input.Request.DraftID == r.DraftID && input.Editing == p.collaboration.Editing {
			if input.Queued {
				return nil, &feature.Rejection{Code: "input_pending", Message: "评论输入仍在处理，请等待界面更新后重试"}
			}
			titleChanged := input.Request.Title != input.BeforeTitle
			bodyChanged := input.Request.Body != input.BeforeBody
			if (titleChanged && r.Title != input.Request.Title) || (bodyChanged && r.Body != input.Request.Body) || (input.Composing && (r.Title != input.Request.Title || r.Body != input.Request.Body)) {
				return nil, &feature.Rejection{Code: "input_in_progress", Message: "评论有尚未交接的本地输入，未覆盖当前内容"}
			}
		}
	}
	before := a.collaborationReadContext(id, r, p)
	v := &collaborationIntent{store: a.collaboration.store, before: before, owner: s, page: p, id: id, request: r, local: a.collaboration.actor == nil}
	if id == "todo.list" || id == "todo.get" || id == "thread.list" || id == "thread.get" {
		v.data, e = collaborationQuery(before, id, r)
		return v, e
	}
	if id == "collaboration.view" {
		if r.Reading != nil && r.Kind != "scroll" {
			return nil, fmt.Errorf("评论阅读位置仅用于滚动")
		}
		if p.todo == nil {
			switch r.Kind {
			case "split", "select", "filter", "tag", "branch", "new", "find-mode", "find-query", "find-move":
				return nil, fmt.Errorf("此操作需要 Todo 页面")
			case "scroll":
				if r.Target == "" {
					return nil, fmt.Errorf("请指定当前讨论面板")
				}
			}
		}
		view := p.collaborationValue()
		switch r.Kind {
		case "find-mode", "find-query", "find-move":
			if err := a.prepareTodoFind(s, p, &view, r); err != nil {
				return nil, err
			}
		case "history-toggle":
			if p.kind != pagekind.Working {
				return nil, fmt.Errorf("此页没有工作区历史评论")
			}
			view.HistoryOpen = !view.HistoryOpen
			view.HistoryConfirm, view.HistoryConfirmRevision = "", 0
		case "history-thread", "history-confirm":
			th, ok := before.Threads[r.Target]
			if p.kind != pagekind.Working || !view.HistoryOpen || !ok || th.Space != space || !isWorkingComment(th.Anchor) || th.Anchor.Worktree != "" && th.Anchor.Worktree != p.repo.Location() {
				return nil, fmt.Errorf("历史讨论不可用")
			}
			row := a.workingCommentRow(s, p, th.ID)
			if r.Kind == "history-confirm" {
				if row.Status != "history" && row.Status != "legacy" {
					return nil, fmt.Errorf("原位置尚未确认失效")
				}
				view.HistoryConfirm, view.HistoryConfirmRevision = r.Target, th.Revision
			} else {
				if view.HistoryThread == r.Target {
					view.HistoryThread = ""
				} else {
					view.HistoryThread = r.Target
				}
				view.HistoryConfirm, view.HistoryConfirmRevision = "", 0
			}
		case "history-cancel":
			view.HistoryConfirm, view.HistoryConfirmRevision = "", 0
		case "split":
			n, err := strconv.ParseFloat(r.Body, 32)
			if err != nil || !viewstate.ValidCoordinate(n) || n < 80 || n > 4000 {
				return nil, fmt.Errorf("无效分隔位置")
			}
			view.Split = float32(n)
		case "expand":
			if r.Status != "true" && r.Status != "false" {
				return nil, fmt.Errorf("无效展开状态")
			}
			if view.Expanded == nil {
				view.Expanded = map[string]bool{}
			}
			view.Expanded[r.Target] = r.Status == "true"
			if p.kind != pagekind.Todo && r.Target == anchorEditor(collaborationAnchor(p)) {
				view.Open = r.Status == "true"
			}
		case "tag":
			switch r.Target {
			case "", "all", "todo", "composite", "comment", "commit", "comparison", "working", "line", "repo", "todo-comment":
			default:
				return nil, fmt.Errorf("无效类型标签")
			}
			view.Tag = r.Target
		case "branch":
			if r.Target != "" {
				found := false
				for _, ref := range s.refs {
					if ref.Name == r.Target && ref.IsCommit() {
						found = true
					}
				}
				if !found {
					return nil, fmt.Errorf("引用不可用")
				}
			}
			view.Branch = r.Target
		case "scroll":
			if view.FindReveal != 0 && view.FindReveal == r.ExpectedRevision {
				view.FindReveal = 0
			}
			y, err := strconv.ParseFloat(r.Body, 64)
			if err != nil || !viewstate.ValidCoordinate(y) || y < 0 || y > 1e8 {
				return nil, fmt.Errorf("无效滚动位置")
			}
			x, err := strconv.ParseFloat(r.Status, 32)
			if err != nil || !viewstate.ValidCoordinate(x) || x < 0 || x > 1e8 {
				return nil, fmt.Errorf("无效列表位置")
			}
			if reading := r.Reading; reading != nil {
				panel := "todo:" + view.Selected
				if p.kind != pagekind.Todo {
					if a.displayedLineDiscussion(s, p, r.Target) {
						panel = r.Target
					} else {
						anchor := a.displayedCollaborationAnchor(s, p)
						panel = anchorEditor(anchor)
						if !windowedWholeDiscussion(anchor) || !view.Open || r.Target != panel {
							return nil, fmt.Errorf("评论面板已变化")
						}
					}
				} else if r.Target != "" {
					return nil, fmt.Errorf("评论面板已变化")
				}
				if r.Source != panel {
					return nil, fmt.Errorf("评论面板已变化")
				}
				if reading.Ordinal < 0 || reading.Ordinal > 1e8 || reading.RowKey == "" || len(reading.RowKey) > 512 {
					return nil, fmt.Errorf("无效评论阅读位置")
				}
				if view.DiscussionReading == nil {
					view.DiscussionReading = make(map[string]workspacesnapshot.AppDiscussionPosition)
				}
				view.DiscussionReading[panel] = workspacesnapshot.AppDiscussionPosition{RowKey: reading.RowKey, Ordinal: reading.Ordinal, Offset: y}
				if p.kind == pagekind.Todo {
					view.ListScroll = float32(x)
				}
				break
			}
			if r.Target != "" {
				if view.Positions == nil {
					view.Positions = map[string]float32{}
				}
				view.Positions[r.Target] = float32(y)
			} else {
				view.Scroll, view.ListScroll = float32(y), float32(x)
			}
		case "collapse":
			co, ok := before.Comments[r.Target]
			if !ok || before.Threads[co.Thread].Space != space {
				return nil, fmt.Errorf("评论不属于该仓库")
			}
			if r.Status != "true" && r.Status != "false" {
				return nil, fmt.Errorf("折叠状态必须为 true 或 false")
			}
			if view.Collapsed == nil {
				view.Collapsed = map[string]bool{}
			}
			if r.Status == "true" {
				view.Collapsed[r.Target] = true
			} else {
				delete(view.Collapsed, r.Target)
				if len(view.Collapsed) == 0 {
					view.Collapsed = nil
				}
			}
		case "toggle":
			view.Open = !view.Open
		case "select":
			if strings.HasPrefix(r.Target, "thread:") {
				th, ok := before.Threads[strings.TrimPrefix(r.Target, "thread:")]
				if !ok || th.Space != space {
					return nil, fmt.Errorf("讨论不属于该仓库")
				}
			} else if t, ok := before.Todos[r.Target]; !ok || t.Space != space {
				return nil, fmt.Errorf("事项不属于该仓库")
			}
			view.selectEntry(r.Target)
		case "thread":
			view.Thread = r.Target
		case "new":
			view.Selected = ""
			view.Editing = "new"
		case "edit":
			if commentEditorTarget(r.Target) != r.Target {
				return nil, fmt.Errorf("请使用 settings.open 打开「草稿」或命令行设置")
			}
			view.Editing = r.Target
			if r.Target != "" {
				if view.Expanded == nil {
					view.Expanded = map[string]bool{}
				}
				key := "todo:" + view.Selected
				if p.kind != pagekind.Todo {
					key = anchorEditor(collaborationAnchor(p))
					view.Open = true
				}
				if p.kind != pagekind.Todo {
					target, _, err := collaborationDraftTarget(before, collaboration.Draft{Kind: r.Target, Space: space})
					if err == nil {
						key = anchorEditor(target)
						if target.Kind == "line" {
							view.Open = p.collaboration.Open
						}
					}
				}
				view.Expanded[key] = true
			}
		case "filter":
			view.Filter = r.Status
			view.Query = r.Title
		case "close":
			view.Editing = ""
			view.Open = false
		case "rebase":
			draftID := p.id + "/" + view.Editing
			d, ok := before.Drafts[draftID]
			if !ok || d.Space != space {
				return nil, fmt.Errorf("草稿不存在")
			}
			probe := collaboration.Clone(before)
			delete(probe.Drafts, draftID)
			fresh, _, err := collaborationDraft(probe, space, p.id, view.Editing)
			if err != nil {
				return nil, err
			}
			d.BaseRevision = fresh.ExpectedRevision
			v.next = collaboration.Clone(before)
			v.next.Drafts[d.ID] = d
		case "resume":
			d, ok := before.Drafts[r.Target]
			if pending, exists := a.collaboration.pending[r.Target]; exists {
				d, ok = pending, true
			}
			if !ok || d.Space != space {
				return nil, fmt.Errorf("草稿不存在")
			}
			// A live editor in another source of the same catalog entry cannot
			// be migrated by the destination-only application path.
			for _, source := range a.sessions.All() {
				if source == s || a.collaborationSpace(source) != space {
					continue
				}
				for _, page := range source.pages.All() {
					if page.id == d.Page && page.collaboration.Editing == d.Kind {
						return nil, &feature.Rejection{Code: "input_in_progress", Message: "草稿仍在另一仓库来源中编辑，请先收起原回复框后重试"}
					}
				}
			}
			if d.Page != p.id && p.kind != pagekind.Todo {
				return nil, fmt.Errorf("请从统一对话框的「草稿」恢复，原位置和正文将保留")
			}
			recoveredAnchor, thread, err := collaborationDraftTarget(before, d)
			if err != nil {
				return nil, err
			}
			if d.Page != p.id {
				d.Recovered = true
			}
			view.Thread = thread
			if p.todo != nil {
				view.Selected = ""
				if recoveredAnchor.Kind == "todo" {
					view.Selected = recoveredAnchor.Todo
				}
				if thread != "" {
					view.Selected = "thread:" + thread
				}
			}
			if p.kind == pagekind.Todo || recoveredAnchor.Kind != "line" {
				view.Open = true
			}
			if view.Expanded == nil {
				view.Expanded = map[string]bool{}
			}
			if p.kind == pagekind.Todo {
				view.Expanded["todo:"+view.Selected] = true
			} else {
				view.Expanded[anchorEditor(recoveredAnchor)] = true
			}
			view.Editing = d.Kind
			v.next = collaboration.Clone(before)
			delete(v.next.Drafts, d.ID)
			d.Page = p.id
			d.ID = p.id + "/" + d.Kind
			if pending, exists := a.collaboration.pending[d.ID]; exists && pending.ID != r.Target {
				return nil, fmt.Errorf("目标页面有尚未保存的草稿，请先处理")
			}
			if _, exists := v.next.Drafts[d.ID]; exists && d.ID != r.Target {
				return nil, fmt.Errorf("当前页面已有同目标草稿，请先处理")
			}
			v.next.Drafts[d.ID] = d
		default:
			return nil, fmt.Errorf("未知协作视图操作")
		}
		if r.Kind == "edit" && r.Target != "" {
			dr, _, err := collaborationDraft(before, space, p.id, r.Target)
			if err != nil {
				return nil, err
			}
			if _, ok := before.Drafts[dr.DraftID]; !ok {
				if dr.Anchor.Kind == "" && dr.Kind == "commit" && !collaborationCommitLoaded(p, dr.OID) {
					return nil, fmt.Errorf("提交不在指定页面的已验证上下文中")
				}
				if dr.Anchor.Kind != "" {
					current := collaborationAnchor(p)
					if dr.Anchor.Kind == "line" {
						current, err = collaborationLineAnchor(p, dr.Anchor.Side, dr.Anchor.Line, dr.Anchor.EndLine)
						if err != nil {
							return nil, err
						}
					}
					if !sameCollaborationAnchor(current, dr.Anchor) {
						return nil, fmt.Errorf("评论对应内容已变化，请重新选择位置")
					}
					dr.Anchor = current
				}
				dr.Kind = r.Target
				dr.RequestID = collaboration.ID()
				v.next, _, v.changed, err = v.store.Prepare(before.Revision, "collaboration.draft", dr, actor, true)
				if err != nil {
					return nil, err
				}
			}
		}
		if r.Kind == "resume" {
			if source := a.current(); source == s {
				active := source.current()
				if active != nil && active != p && r.Target == active.id+"/"+active.collaboration.Editing {
					if err := a.handoffCollaborationInput(source, active); err != nil {
						return nil, err
					}
					revision, _, _, _ := v.store.Summary()
					if revision != before.Revision {
						return a.resolveCollaboration(id, originalRequest)
					}
				}
			}
		}
		if p.replacesCollaborationMount(view) {
			if err := a.handoffCollaborationInput(s, p); err != nil {
				return nil, err
			}
			revision, _, _, _ := v.store.Summary()
			if revision != before.Revision {
				return a.resolveCollaboration(id, originalRequest)
			}
		}
		v.view = &view
		if r.Kind == "resume" || r.Kind == "rebase" {
			v.changed = v.next.Version != 0 && !reflect.DeepEqual(before, v.next)
		}
		return v, nil
	}
	if id == "collaboration.grant" || id == "collaboration.revoke" {
		v.next = collaboration.Clone(before)
		if id == "collaboration.grant" {
			if strings.TrimSpace(r.Title) == "" {
				return nil, fmt.Errorf("请输入AI客户端名称")
			}
			secret := collaboration.ID() + collaboration.ID()
			g := collaboration.Grant{ID: collaboration.ID(), Space: space, Name: r.Title, Hash: collaboration.Hash(secret), StatusWrite: r.StatusWrite}
			v.next.Grants[g.ID] = g
			v.secret = secret
			v.result = collaboration.Result{ID: g.ID, Kind: "grant", Revision: 1}
		} else {
			g, ok := v.next.Grants[r.Target]
			if !ok || g.Space != space {
				return nil, fmt.Errorf("授权不存在")
			}
			g.Revoked = true
			v.next.Grants[g.ID] = g
			v.result = collaboration.Result{ID: g.ID, Kind: "grant"}
		}
		v.changed = !reflect.DeepEqual(before, v.next)
		return v, nil
	}
	// Large immutable payloads stay in Core. UI submits only identity fields.
	if d, ok := before.Drafts[r.DraftID]; ok && d.Space == space && d.Page == p.id {
		if r.Anchor.Patch != "" && r.Anchor.Patch != d.Anchor.Patch {
			return nil, fmt.Errorf("草稿快照不匹配")
		}
		r.Anchor.Patch = d.Anchor.Patch
		v.recovered = d.Recovered && p.kind == pagekind.Todo && actor.Kind == "user"
	}
	if id == "thread.create" && r.Anchor.Kind != "" {
		expected := collaborationAnchor(p)
		if v.recovered {
			expected = before.Drafts[r.DraftID].Anchor
		}
		if r.Anchor.Kind == "line" && !v.recovered {
			var err error
			expected, err = collaborationLineAnchor(p, r.Anchor.Side, r.Anchor.Line, r.Anchor.EndLine)
			if err != nil {
				return nil, err
			}
		}
		if !sameCollaborationAnchor(expected, r.Anchor) {
			return nil, fmt.Errorf("评论对应内容已变化，草稿保留；请返回原版本或重新选择位置")
		}
		if d, ok := before.Drafts[r.DraftID]; ok && d.Space == space && sameCollaborationAnchor(d.Anchor, expected) {
			expected = d.Anchor
		}
		if v.recovered && isWorkingComment(expected) {
			return nil, fmt.Errorf("请回到工作区重新选择评论位置，原草稿保留")
		}
		r.Anchor = expected
		v.request = r
	}
	if id == "thread.delete" {
		th, ok := before.Threads[r.Target]
		if p.kind != pagekind.Working || p.collaboration.HistoryConfirm != r.Target || !ok || th.Space != space || !isWorkingComment(th.Anchor) || th.Anchor.Worktree != "" && th.Anchor.Worktree != p.repo.Location() {
			return nil, fmt.Errorf("请在工作区确认删除该历史话题")
		}
		if p.collaboration.HistoryConfirmRevision != th.Revision || r.ExpectedRevision != th.Revision {
			return nil, fmt.Errorf("话题已更新，请重新确认删除")
		}
		row := a.workingCommentRow(s, p, th.ID)
		if row.Status != "history" && row.Status != "legacy" {
			return nil, fmt.Errorf("原位置尚未确认失效")
		}
		for _, pending := range a.collaboration.pending {
			if collaboration.DraftBelongsToThread(before, pending, th.ID) {
				return nil, fmt.Errorf("此话题有未保存草稿，不能删除")
			}
		}
		if err := a.handoffCollaborationInput(s, p); err != nil {
			return nil, err
		}
		if revision, _, _, _ := v.store.Summary(); revision != before.Revision {
			return a.resolveCollaboration(id, originalRequest)
		}
	}
	if id == "thread.create" && r.Kind == "commit" && !v.recovered {
		found := p.commit.OID == r.OID
		if d, ok := before.Drafts[r.DraftID]; ok && d.Space == space && d.Kind == "thread:commit:"+r.OID {
			found = true
		}
		for _, co := range p.timeline.All() {
			found = found || co.OID == r.OID
		}
		if !found {
			return nil, fmt.Errorf("提交不在指定页面的已验证上下文中")
		}
	}
	if id == "collaboration.draft" {
		prefix := p.id + "/"
		if !strings.HasPrefix(r.DraftID, prefix) {
			return nil, fmt.Errorf("草稿不属于指定页面")
		}
		r.Kind = strings.TrimPrefix(r.DraftID, prefix)
		canonical, _, err := collaborationDraft(before, space, p.id, r.Kind)
		if err != nil {
			return nil, err
		}
		if _, exists := before.Drafts[r.DraftID]; !exists && canonical.Anchor.Kind == "" && canonical.Kind == "commit" && !collaborationCommitLoaded(p, canonical.OID) {
			return nil, fmt.Errorf("提交不在指定页面的已验证上下文中")
		}
		if _, exists := before.Drafts[r.DraftID]; !exists && canonical.Anchor.Kind != "" {
			current := collaborationAnchor(p)
			if canonical.Anchor.Kind == "line" {
				current, err = collaborationLineAnchor(p, canonical.Anchor.Side, canonical.Anchor.Line, canonical.Anchor.EndLine)
				if err != nil {
					return nil, err
				}
			}
			if !sameCollaborationAnchor(current, canonical.Anchor) || r.Anchor.Patch != "" {
				return nil, fmt.Errorf("请先从已读取的位置创建评论草稿")
			}
			r.Anchor, canonical.Anchor = current, current
		}
		if canonical.Target != r.Target || canonical.Parent != r.Parent || canonical.Anchor != r.Anchor || canonical.ExpectedRevision != r.ExpectedRevision {
			return nil, fmt.Errorf("草稿目标不匹配")
		}
	}
	v.next, v.result, v.changed, e = v.store.Prepare(before.Revision, id, r, actor, allowed)
	if e != nil {
		return nil, e
	}
	return v, nil
}
func (a *App) newCollaborationExecution(result cmdexec.Result, v *collaborationIntent) (*cmdexec.Execution, error) {
	if v.page == nil {
		target := cmdkernel.Target{Path: v.request.Repository, Revision: strconv.FormatUint(v.before.Revision, 10)}
		k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Target: target})
		if err != nil {
			return nil, err
		}
		k.OnTerminal = func() { v.next = collaboration.State{}; v.before = collaboration.State{}; v.secret = "" }
		return cmdexec.New(result, k, v), nil
	}
	binding, err := a.bindingForTask(a.executionForLocation(v.page.repo.Location()))
	if err != nil {
		return nil, err
	}
	k, e := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Binding: binding, Guard: a.historyOwnerGuard(v.owner, v.page), Target: cmdkernel.Target{Owner: a.historyOwnerGuard(v.owner, v.page).Owner, Path: a.collaborationSpace(v.owner), Revision: strconv.FormatUint(v.before.Revision, 10)}})
	if e != nil {
		return nil, e
	}
	x := cmdexec.New(result, k, v)
	k.OnTerminal = func() { v.next = collaboration.State{}; v.before = collaboration.State{}; v.secret = "" }
	return x, nil
}
func (a *App) applyCollaboration(e *cmdexec.Execution) error {
	v := collaborationOf(e)
	if v == nil || a.closing || v.store != a.collaboration.store {
		return fmt.Errorf("协作执行目标已失效")
	}
	if v.page == nil {
		return a.applyPagelessCollaboration(e, v)
	}
	s, p, err := a.collaborationOwner(a.repositoryCommandKey(v.owner), v.page.id)
	if err != nil || s != v.owner || p != v.page {
		return fmt.Errorf("协作页面已关闭")
	}
	if v.id == "thread.create" && v.request.Anchor.Worktree != "" && !v.verified && !v.recovered {
		repo := v.page.repo
		anchor := v.request.Anchor
		a.taskRepo(&v.page.sourceJob, repo, "verify-comment-location", func(ctx context.Context) (func(), error) {
			scopeOnly, err := a.verifyWorkingComment(ctx, repo, anchor)
			if err != nil {
				return nil, err
			}
			return func() {
				current := collaborationAnchor(v.page)
				var err error
				if v.request.Anchor.Kind == "line" {
					current, err = collaborationLineAnchor(v.page, v.request.Anchor.Side, v.request.Anchor.Line, v.request.Anchor.EndLine)
				}
				if err != nil || !sameCollaborationAnchor(current, v.request.Anchor) {
					e.Fail("stale_comment_anchor", "评论位置已变化，草稿保留")
					return
				}
				if scopeOnly && v.changed {
					thread := v.next.Threads[v.result.ID]
					thread.Anchor.ScopeOnly = true
					v.next.Threads[thread.ID] = thread
				}
				v.verified = true
				if err := a.applyCollaboration(e); err != nil {
					e.Fail("comment_publish_failed", err.Error())
				}
			}, nil
		})
		return nil
	}
	if v.id == "thread.delete" && !v.verified {
		anchor := v.before.Threads[v.request.Target].Anchor
		if anchor.Worktree != "" {
			repo := p.repo
			a.taskRepo(&p.sourceJob, repo, "verify-historical-comment", func(ctx context.Context) (func(), error) {
				row := workingcommentread.Read(ctx, repo, map[string]collaboration.Anchor{v.request.Target: anchor})[v.request.Target]
				return func() {
					if row.Status != "history" || p.repo != repo || p.collaboration.HistoryConfirm != v.request.Target ||
						p.collaboration.HistoryConfirmRevision != v.request.ExpectedRevision {
						e.Fail("comment_location_changed", "原位置已变化或暂不可核对，未删除话题")
						return
					}
					v.verified = true
					if err := a.applyCollaboration(e); err != nil {
						e.Fail("comment_delete_failed", err.Error())
					}
				}, nil
			})
			return nil
		}
	}
	if v.id == "collaboration.view" && !v.changed {
		revision, _, _, _ := v.store.Summary()
		if revision != v.before.Revision {
			return fmt.Errorf("协作记录已变化，请重试")
		}
	}
	guard := e.Kernel.Guard
	live := a.liveOpenPageGuard(v.owner, v.page)
	if !guard.Matches(live) {
		return fmt.Errorf("协作页面已变化，草稿保留")
	}
	before := cmdkernel.Target{Owner: guard.Owner, Path: a.collaborationSpace(v.owner), Revision: strconv.FormatUint(v.before.Revision, 10)}
	after := before
	if v.changed {
		if err = a.collaboration.store.Commit(v.before.Revision, v.next); err != nil {
			if v.id == "collaboration.draft" {
				d := v.next.Drafts[v.request.DraftID]
				_ = e.Kernel.CommitGuard(guard, live, []cmdkernel.Effect{{Kind: "collaboration.draft.unsaved", Before: before, After: before}}, func() cmdkernel.StateToken {
					if a.collaboration.pending == nil {
						a.collaboration.pending = map[string]collaboration.Draft{}
					}
					a.collaboration.pending[d.ID] = d
					return a.uiStateToken()
				})
			}
			return err
		}
		after.Revision = strconv.FormatUint(v.before.Revision+1, 10)
		after.ObjectIDs = []string{v.result.ID}
	}
	err = e.Kernel.CommitGuard(guard, live, []cmdkernel.Effect{{Kind: "collaboration.applied", Before: before, After: after}}, func() cmdkernel.StateToken {
		if v.id == "thread.delete" {
			view := v.page.collaborationValue()
			view.HistoryConfirm, view.HistoryConfirmRevision = "", 0
			if view.HistoryThread == v.request.Target {
				view.HistoryThread = ""
			}
			v.page.installCollaborationView(view)
		}
		if v.id == "collaboration.view" && v.request.Kind == "resume" {
			old, ok := v.before.Drafts[v.request.Target]
			if pending, exists := a.collaboration.pending[v.request.Target]; exists {
				old, ok = pending, true
			}
			if ok && old.Page != v.page.id {
				for _, source := range v.owner.pages.All() {
					if source.id == old.Page && source.collaboration.Editing == old.Kind {
						source.finishEditor("")
					}
				}
			}
			delete(a.collaboration.pending, v.request.Target)
		}
		if v.request.DraftID != "" && (v.changed || v.id == "collaboration.draft.discard") {
			delete(a.collaboration.pending, v.request.DraftID)
		}
		if v.view != nil {
			v.page.installCollaborationView(*v.view)
			if v.page.kind == pagekind.Todo && v.id == "collaboration.view" && (v.request.Kind == "new" || v.request.Kind == "edit" || v.request.Kind == "resume") && v.view.Editing != "" {
				v.page.info = v.page.info.WithHidden(false)
			}
			a.todoFindSerial = max(a.todoFindSerial, v.view.FindReveal)
			if v.id == "collaboration.view" && v.request.Kind == "split" {
				layout := a.tabLayouts[v.page.kind]
				layout.PaneSplit = v.view.Split
				a.setTabLayout(v.page.kind, layout)
			}
		}
		if v.id == "collaboration.revoke" {
			a.collaboration.secret = ""
		}
		if v.local && v.changed && v.request.DraftID == v.page.id+"/"+v.page.collaboration.Editing && (v.id == "todo.create" || v.id == "todo.update" || v.id == "todo.create-from-thread") && v.page.collaboration.Editing != "" {
			v.page.finishEditor(v.result.ID)
		}
		if v.local && v.changed && v.request.DraftID == v.page.id+"/"+v.page.collaboration.Editing && (v.id == "thread.create" || v.id == "comment.reply" || v.id == "comment.edit" || v.id == "collaboration.draft.discard") {
			v.page.finishEditor("")
		}
		if v.secret != "" {
			a.collaboration.secret = v.secret
			a.collaboration.secretClient = v.result.ID
		}
		return a.uiStateToken()
	})
	if err == nil && v.id == "collaboration.view" && (v.request.Kind == "toggle" || v.request.Kind == "history-toggle") {
		a.maintainWorkingCommentLocations(v.owner, v.page)
	}
	if err == nil && v.id == "collaboration.view" && v.request.Kind == "branch" {
		a.maintainCollaborationIndex(v.owner, v.page)
	}
	if err == nil && v.id == "collaboration.view" && v.request.Kind == "split" {
		err = a.checkpoint(true)
	}
	if err == nil {
		if v.data != nil {
			e.Result.Data = v.data
		} else {
			e.Result.Data = v.result
		}
	}
	return err
}
func collaborationDefinitions() []commandDefinition {
	str := func(n, t string) feature.Parameter { return feature.Parameter{Name: n, Title: t, Type: "string"} }
	params := []feature.Parameter{{Name: "anchor", Title: "评论定位", Type: "object", Fields: []feature.Parameter{str("kind", "类型"), str("oid", "提交"), str("source", "来源"), str("todo", "Todo"), str("old", "旧版本"), str("new", "新版本"), str("path", "文件"), str("side", "侧"), str("worktree", "工作区位置"), str("context", "原文指纹"), {Name: "line", Title: "起始行", Type: "integer"}, {Name: "endLine", Title: "结束行", Type: "integer"}}}, str("parent", "父评论ID"), str("cursor", "分页游标"), {Name: "limit", Title: "页大小", Type: "integer"}, str("repository", "仓库身份"), str("page", "页面ID"), str("target", "目标ID"), str("title", "标题"), str("body", "正文"), str("status", "状态"), str("oid", "完整提交ID"), str("source", "来源ID"), str("kind", "目标类型"), str("draftId", "草稿ID"), str("requestId", "幂等请求ID"), {Name: "expectedRevision", Title: "预期版本", Type: "integer"}, {Name: "statusWrite", Title: "允许AI状态管理", Type: "boolean"}}
	def := func(id string, h commandHandler, ad feature.Admission, undo commandUndo, ct commandContract, title string) commandDefinition {
		parameters := params
		if id == "todo.create" || id == "collaboration.draft" {
			parameters = append(parameters[:len(parameters):len(parameters)], str("todoType", "事项类型"))
		}
		if id == "todo.create" || id == "todo.update" {
			parameters = append(parameters[:len(parameters):len(parameters)], feature.Parameter{
				Name: "itemChanges", Title: "有序引用修改", Type: "object[]",
				Fields: []feature.Parameter{str("action", "动作"), str("id", "条目 ID"), str("note", "说明"),
					{Name: "position", Title: "新位置", Type: "integer"}, {Name: "item", Title: "已解析引用", Type: "object",
						Fields: []feature.Parameter{str("kind", "目标类型"), str("target", "目标 ID"), str("note", "说明")}}},
			})
		}
		if id == "todo.update" {
			parameters = append(parameters, feature.Parameter{Name: "markNumber", Title: "临时标记号", Type: "integer"}, str("viewToken", "标记现场"))
		}
		if id == "collaboration.view" {
			parameters = append(parameters, feature.Parameter{Name: "reading", Title: "评论阅读锚点", Type: "object", Fields: []feature.Parameter{
				str("rowKey", "可见行标识"), {Name: "ordinal", Title: "行顺序", Type: "integer"},
			}})
		}
		return commandDefinition{async: id == "thread.create" || id == "thread.delete" || id == "collaboration.view", handler: h, admission: ad, undo: undo, contract: ct, UICommandSpec: UICommandSpec{ID: id, Title: title, Parameters: parameters}, action: "collaboration"}
	}
	return []commandDefinition{
		def("todo.list", handleQueryTodoList, feature.AdmitResolved, undoNone, contract(availableObservation, stateObservation, feature.ResultObservation), "查询仓库 Todo"),
		def("todo.get", handleQueryTodoGet, feature.AdmitResolved, undoNone, contract(availableObservation, stateObservation, feature.ResultObservation), "读取 Todo"),
		def("thread.list", handleQueryThreadList, feature.AdmitResolved, undoNone, contract(availableObservation, stateObservation, feature.ResultObservation), "查询讨论"),
		def("thread.get", handleQueryThreadGet, feature.AdmitResolved, undoNone, contract(availableObservation, stateObservation, feature.ResultObservation), "读取讨论"),
		def("todo.create", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "创建待办事项"),
		def("todo.update", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "编辑待办事项"),
		def("todo.status", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "设置事项状态"),
		def("todo.archive", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "归档事项"),
		def("todo.restore", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "恢复事项"),
		def("todo.create-from-thread", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "评论创建 Todo"),
		def("thread.create", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "创建整体评论"),
		def("thread.resolve", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "解决讨论"),
		def("thread.reopen", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "重新打开讨论"),
		def("thread.delete", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "删除历史话题"),
		def("comment.reply", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "回复评论"),
		def("comment.edit", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "编辑评论"),
		def("comment.retract", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "撤回评论"),
		def("comment.restore", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "恢复评论"),
		def("collaboration.draft", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "保存讨论草稿"),
		def("collaboration.draft.discard", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "丢弃讨论草稿"),
		def("collaboration.view", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "设置讨论页面视图"),
		def("collaboration.client", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "管理 AI 客户端"),
		def("collaboration.management", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "选择协作管理对象"),
		def("collaboration.grant", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "授权 AI 访问仓库讨论"),
		def("collaboration.revoke", handleCollaboration, feature.AdmitResolved, undoNone, contract(availableBase, stateCollaboration, feature.ResultCollaboration), "撤销 AI 协作授权"),
	}
}

func collaborationTitle(id string) string {
	labels := map[string]string{"todo.list": "查询仓库Todo", "todo.get": "读取Todo", "thread.list": "查询讨论", "thread.get": "读取讨论", "todo.create": "创建待办事项", "todo.update": "编辑待办事项", "todo.status": "设置事项状态", "todo.archive": "归档事项", "todo.restore": "恢复事项", "todo.create-from-thread": "评论创建Todo", "thread.create": "创建整体评论", "thread.resolve": "解决讨论", "thread.reopen": "重新打开讨论", "comment.reply": "回复评论", "comment.edit": "编辑评论", "comment.retract": "撤回评论", "comment.restore": "恢复评论", "collaboration.draft": "保存讨论草稿", "collaboration.draft.discard": "丢弃讨论草稿", "collaboration.view": "设置讨论页面视图", "collaboration.grant": "授权AI访问仓库讨论", "collaboration.revoke": "撤销AI协作授权"}
	return labels[id]
}
func (a *App) submitCollaboration(id string, r collaboration.Request) cmdexec.Result {
	if r.RequestID == "" {
		r.RequestID = collaboration.ID()
	}
	raw, _ := json.Marshal(r)
	return a.invokeRawCommand(id, "button", raw)
}

func collaborationWriteCommand(id string) bool {
	for _, key := range collaborationWriteIDs() {
		if key == id {
			return true
		}
	}
	return false
}

func (r *collaborationRuntime) snapshot() collaboration.State {
	if r.store == nil {
		return collaboration.State{}
	}
	rev, _, _, _ := r.store.Summary()
	if r.cached.Version == 0 || r.cached.Revision != rev {
		r.cached = r.store.Snapshot()
	}
	return r.cached
}

func commentEditorTarget(editing string) string {
	if editing == "drafts" || editing == "grants" {
		return ""
	}
	return editing
}

func cloneCollaborationView(v collaborationView) collaborationView {
	v.Editing = commentEditorTarget(v.Editing)
	v.DiscussionReading = maps.Clone(v.DiscussionReading)
	if v.Positions != nil {
		m := map[string]float32{}
		for k, x := range v.Positions {
			m[k] = x
		}
		v.Positions = m
	}
	if v.Expanded != nil {
		v.Expanded = cloneFlags(v.Expanded)
	}
	if v.Collapsed != nil {
		v.Collapsed = cloneFlags(v.Collapsed)
	}
	return v
}
