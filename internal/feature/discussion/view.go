package discussion

import (
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
	"xggit/internal/viewstate"
	"xggit/internal/workspacesnapshot"
)

func (v *Change) prepareView(h Host, access Environment, p Page, actor collaboration.Actor, originalRequest collaboration.Request) (*Change, error) {
	r, before, space, id := v.request, v.before, p.Space, v.id
	if r.Reading != nil && r.Kind != "scroll" {
		return nil, fmt.Errorf("评论阅读位置仅用于滚动")
	}
	if !p.Notes.HasList() {
		switch r.Kind {
		case "split", "select", "filter", "tag", "branch", "new", "find-mode", "find-query", "find-move":
			return nil, fmt.Errorf("此操作需要 Todo 页面")
		case "scroll":
			if r.Target == "" {
				return nil, fmt.Errorf("请指定当前讨论面板")
			}
		}
	}
	view := p.Notes.View()
	if err := v.transform(h, access, p, &view); err != nil {
		return nil, err
	}
	if r.Kind == "edit" && r.Target != "" {
		dr, _, err := DraftRequest(before, space, p.ID, r.Target)
		if err != nil {
			return nil, err
		}
		if _, ok := before.Drafts[dr.DraftID]; !ok {
			if dr.Anchor.Kind == "" && dr.Kind == "commit" && !p.CommitLoaded(dr.OID) {
				return nil, fmt.Errorf("提交不在指定页面的已验证上下文中")
			}
			if dr.Anchor.Kind != "" {
				current := p.Content.Anchor
				if dr.Anchor.Kind == "line" {
					current, err = p.Content.Line(dr.Anchor.Side, dr.Anchor.Line, dr.Anchor.EndLine)
					if err != nil {
						return nil, err
					}
				}
				if !SameAnchor(current, dr.Anchor) {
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
		for editor := range h.Editors(space) {
			if editor.Active && editor.SameSource && !editor.Target && r.Target == editor.Page+"/"+editor.Editing {
				if err := h.Handoff(true); err != nil {
					return nil, err
				}
				if revision, _, _, _ := v.store.Summary(); revision != before.Revision {
					return Resolve(h, id, originalRequest)
				}
				break
			}
		}
	}
	if p.Notes.ReplacesMount(view) {
		if err := h.Handoff(false); err != nil {
			return nil, err
		}
		revision, _, _, _ := v.store.Summary()
		if revision != before.Revision {
			return Resolve(h, id, originalRequest)
		}
	}
	v.view = &view
	if r.Kind == "resume" || r.Kind == "rebase" {
		v.changed = v.next.Version != 0 && !reflect.DeepEqual(before, v.next)
	}
	return v, nil
}
func (v *Change) transform(h Host, access Environment, p Page, view *View) error {
	r, before, space := v.request, v.before, p.Space
	switch r.Kind {
	case "find-mode", "find-query", "find-move":
		if err := prepareFind(h, p, view, r); err != nil {
			return err
		}
	case "history-toggle":
		if p.Kind != pagekind.Working {
			return fmt.Errorf("此页没有工作区历史评论")
		}
		view.HistoryOpen = !view.HistoryOpen
		view.HistoryConfirm, view.HistoryConfirmRevision = "", 0
	case "history-thread", "history-confirm":
		th, ok := before.Threads[r.Target]
		if p.Kind != pagekind.Working || !view.HistoryOpen || !ok || th.Space != space || !Working(th.Anchor) || th.Anchor.Worktree != "" && th.Anchor.Worktree != p.Location {
			return fmt.Errorf("历史讨论不可用")
		}
		row := h.Panel(th.ID)
		if r.Kind == "history-confirm" {
			if row.Status != "history" && row.Status != "legacy" {
				return fmt.Errorf("原位置尚未确认失效")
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
			return fmt.Errorf("无效分隔位置")
		}
		view.Split = float32(n)
	case "expand":
		if r.Status != "true" && r.Status != "false" {
			return fmt.Errorf("无效展开状态")
		}
		if view.Expanded == nil {
			view.Expanded = map[string]bool{}
		}
		view.Expanded[r.Target] = r.Status == "true"
		if p.Kind != pagekind.Todo && r.Target == collaboration.AnchorEditor(p.Content.Anchor) {
			view.Open = r.Status == "true"
		}
	case "tag":
		switch r.Target {
		case "", "all", "todo", "composite", "comment", "commit", "comparison", "working", "line", "repo", "todo-comment":
		default:
			return fmt.Errorf("无效类型标签")
		}
		view.Tag = r.Target
	case "branch":
		if r.Target != "" {
			found := false
			for _, ref := range p.Refs {
				if ref.Name == r.Target && ref.IsCommit() {
					found = true
				}
			}
			if !found {
				return fmt.Errorf("引用不可用")
			}
		}
		view.Branch = r.Target
	case "scroll":
		if view.FindReveal != 0 && view.FindReveal == r.ExpectedRevision {
			view.FindReveal = 0
		}
		y, err := strconv.ParseFloat(r.Body, 64)
		if err != nil || !viewstate.ValidCoordinate(y) || y < 0 || y > 1e8 {
			return fmt.Errorf("无效滚动位置")
		}
		x, err := strconv.ParseFloat(r.Status, 32)
		if err != nil || !viewstate.ValidCoordinate(x) || x < 0 || x > 1e8 {
			return fmt.Errorf("无效列表位置")
		}
		if reading := r.Reading; reading != nil {
			panel := "todo:" + view.Selected
			if p.Kind != pagekind.Todo {
				readingPanel := h.Panel(r.Target)
				if readingPanel.Line {
					panel = r.Target
				} else {
					anchor := readingPanel.Anchor
					panel = collaboration.AnchorEditor(anchor)
					if !Windowed(anchor) || !view.Open || r.Target != panel {
						return fmt.Errorf("评论面板已变化")
					}
				}
			} else if r.Target != "" {
				return fmt.Errorf("评论面板已变化")
			}
			if r.Source != panel {
				return fmt.Errorf("评论面板已变化")
			}
			if reading.Ordinal < 0 || reading.Ordinal > 1e8 || reading.RowKey == "" || len(reading.RowKey) > 512 {
				return fmt.Errorf("无效评论阅读位置")
			}
			if view.DiscussionReading == nil {
				view.DiscussionReading = make(map[string]workspacesnapshot.AppDiscussionPosition)
			}
			view.DiscussionReading[panel] = workspacesnapshot.AppDiscussionPosition{RowKey: reading.RowKey, Ordinal: reading.Ordinal, Offset: y}
			if p.Kind == pagekind.Todo {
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
			return fmt.Errorf("评论不属于该仓库")
		}
		if r.Status != "true" && r.Status != "false" {
			return fmt.Errorf("折叠状态必须为 true 或 false")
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
				return fmt.Errorf("讨论不属于该仓库")
			}
		} else if t, ok := before.Todos[r.Target]; !ok || t.Space != space {
			return fmt.Errorf("事项不属于该仓库")
		}
		*view = view.Selecting(r.Target)
	case "thread":
		view.Thread = r.Target
	case "new":
		view.Selected = ""
		view.Editing = "new"
	case "edit":
		if EditorTarget(r.Target) != r.Target {
			return fmt.Errorf("请使用 settings.open 打开「草稿」或命令行设置")
		}
		view.Editing = r.Target
		if r.Target != "" {
			if view.Expanded == nil {
				view.Expanded = map[string]bool{}
			}
			key := "todo:" + view.Selected
			if p.Kind != pagekind.Todo {
				key = collaboration.AnchorEditor(p.Content.Anchor)
				view.Open = true
			}
			if p.Kind != pagekind.Todo {
				target, _, err := DraftTarget(before, collaboration.Draft{Kind: r.Target, Space: space})
				if err == nil {
					key = collaboration.AnchorEditor(target)
					if target.Kind == "line" {
						view.Open = p.Notes.Open()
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
		draftID := p.ID + "/" + view.Editing
		d, ok := before.Drafts[draftID]
		if !ok || d.Space != space {
			return fmt.Errorf("草稿不存在")
		}
		probe := collaboration.Clone(before)
		delete(probe.Drafts, draftID)
		fresh, _, err := DraftRequest(probe, space, p.ID, view.Editing)
		if err != nil {
			return err
		}
		d.BaseRevision = fresh.ExpectedRevision
		v.next = collaboration.Clone(before)
		v.next.Drafts[d.ID] = d
	case "resume":
		d, ok := before.Drafts[r.Target]
		if pending, exists := access.Local.Pending(r.Target); exists {
			d, ok = pending, true
		}
		if !ok || d.Space != space {
			return fmt.Errorf("草稿不存在")
		}
		// A live editor in another source of the same catalog entry cannot
		// be migrated by the destination-only application path.
		for editor := range h.Editors(space) {
			if !editor.SameSource && editor.Page == d.Page && editor.Editing == d.Kind {
				return &feature.Rejection{Code: "input_in_progress", Message: "草稿仍在另一仓库来源中编辑，请先收起原回复框后重试"}
			}
		}
		if d.Page != p.ID && p.Kind != pagekind.Todo {
			return fmt.Errorf("请从统一对话框的「草稿」恢复，原位置和正文将保留")
		}
		recoveredAnchor, thread, err := DraftTarget(before, d)
		if err != nil {
			return err
		}
		if d.Page != p.ID {
			d.Recovered = true
		}
		view.Thread = thread
		if p.Notes.HasList() {
			view.Selected = ""
			if recoveredAnchor.Kind == "todo" {
				view.Selected = recoveredAnchor.Todo
			}
			if thread != "" {
				view.Selected = "thread:" + thread
			}
		}
		if p.Kind == pagekind.Todo || recoveredAnchor.Kind != "line" {
			view.Open = true
		}
		if view.Expanded == nil {
			view.Expanded = map[string]bool{}
		}
		if p.Kind == pagekind.Todo {
			view.Expanded["todo:"+view.Selected] = true
		} else {
			view.Expanded[collaboration.AnchorEditor(recoveredAnchor)] = true
		}
		view.Editing = d.Kind
		v.next = collaboration.Clone(before)
		delete(v.next.Drafts, d.ID)
		d.Page = p.ID
		d.ID = p.ID + "/" + d.Kind
		if pending, exists := access.Local.Pending(d.ID); exists && pending.ID != r.Target {
			return fmt.Errorf("目标页面有尚未保存的草稿，请先处理")
		}
		if _, exists := v.next.Drafts[d.ID]; exists && d.ID != r.Target {
			return fmt.Errorf("当前页面已有同目标草稿，请先处理")
		}
		v.next.Drafts[d.ID] = d
	default:
		return fmt.Errorf("未知协作视图操作")
	}
	return nil
}
