package discussion

import (
	"errors"
	"fmt"
	"strings"
	"xggit/internal/collaboration"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
)

// Change owns an isolated candidate until the kernel has checked its
// store and page. Nothing below is included in a public receipt.
type Change struct {
	store        *collaboration.Store
	changed      bool
	recovered    bool
	verified     bool
	request      collaboration.Request
	local        bool
	data         any
	before, next collaboration.State
	result       collaboration.Result

	view              *View
	secret            string
	id                string
	managementSection string
}

func Resolve(h Host, id string, r collaboration.Request) (*Change, error) {
	access := h.Resources()
	if r.RequestID == "" && access.Actor == nil {
		r.RequestID = access.IntentID
	}
	originalRequest := r
	if h.Closing() {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if access.Store == nil {
		return nil, fmt.Errorf("协作存储不可用：%s", access.Failure)
	}
	if id == "collaboration.client" || id == "collaboration.management" || id == "collaboration.draft.discard" && r.Kind == "management" {
		return management(h, access, id, r)
	}
	actor := collaboration.Actor{ID: "local-user", Name: "你", Kind: "user"}
	allowed := true
	if access.Actor != nil {
		actor = *access.Actor
		allowed = access.StatusAllowed
		if !requests[id].remote() {
			return nil, fmt.Errorf("外部客户端不可操作用户页面、草稿或授权")
		}
	}
	if access.publication != nil {
		resolved, err := access.publication.restore(id, r)
		if err != nil {
			return nil, err
		}
		return publication(access.Store, id, resolved, actor)
	}
	if r.CLICompositeKey != "" || access.Actor != nil && r.MarkNumber != 0 {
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
	if id == "todo.update" && access.Actor == nil && r.Repository != "" && r.Page == "" && r.DraftID == "" && access.Catalog != nil {
		ref, ok := access.Catalog.Snapshot().Resolve(r.Repository)
		if !ok {
			return nil, fmt.Errorf("仓库尚未登记")
		}
		r.Repository = ref.EntryID
		store := access.Store
		before := store.Context([]string{r.Target}, nil)
		v := &Change{store: store, before: before, request: r, id: id, local: true}
		var err error
		v.next, v.result, v.changed, err = store.Prepare(before.Revision, id, r, actor, allowed)
		return v, err
	}
	p, e := h.Page(id, r)
	if e != nil {
		return nil, e
	}
	space := p.Space
	if space == "" {
		return nil, fmt.Errorf("仓库尚未登记")
	}
	r.Repository = space
	if r.MarkNumber != 0 {
		if p.Mark == nil {
			return nil, fmt.Errorf("组合来源缺少已核验的入口")
		}
		r.ItemChanges = []collaboration.TodoItemChange{{Action: "add", Item: *p.Mark}}
		r.MarkNumber, r.ViewToken = 0, ""
	}
	if id == "todo.update" && r.Kind != "" && !strings.HasPrefix(r.Kind, "item-note:") {
		return nil, fmt.Errorf("引用说明草稿类型无效")
	}
	if id == "todo.update" && strings.HasPrefix(r.Kind, "item-note:") {
		parts := strings.SplitN(r.Kind, ":", 3)
		if len(parts) != 3 || parts[1] != r.Target || p.Notes.Editing() != r.Kind ||
			r.DraftID != p.ID+"/"+r.Kind || len(r.ItemChanges) != 0 {
			return nil, fmt.Errorf("引用说明不属于当前草稿")
		}
		r.ItemChanges = []collaboration.TodoItemChange{{Action: "note", ID: parts[2], Note: r.Body}}
	}
	if id == "collaboration.draft" {
		for editor := range h.Editors(space) {
			input := editor.Input
			if !editor.Target || input == nil || input.Request.DraftID != r.DraftID || input.Editing != p.Notes.Editing() {
				continue
			}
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
	before := ReadContext(access.Store, id, r, p.ID)
	v := &Change{store: access.Store, before: before, id: id, request: r, local: access.Actor == nil}
	if id == "todo.list" || id == "todo.get" || id == "thread.list" || id == "thread.get" {
		v.data, e = Query(before, id, r)
		return v, e
	}
	if id == "collaboration.view" {
		return v.prepareView(h, access, p, actor, originalRequest)
	}
	if id == "collaboration.grant" || id == "collaboration.revoke" {
		return v.prepareGrant()
	}
	// Large immutable payloads stay in Core. UI submits only identity fields.
	if d, ok := before.Drafts[r.DraftID]; ok && d.Space == space && d.Page == p.ID {
		if r.Anchor.Patch != "" && r.Anchor.Patch != d.Anchor.Patch {
			return nil, fmt.Errorf("草稿快照不匹配")
		}
		r.Anchor.Patch = d.Anchor.Patch
		v.recovered = d.Recovered && p.Kind == pagekind.Todo && actor.Kind == "user"
	}
	if id == "thread.create" && r.Anchor.Kind != "" {
		expected := p.Content.Anchor
		if v.recovered {
			expected = before.Drafts[r.DraftID].Anchor
		}
		if r.Anchor.Kind == "line" && !v.recovered {
			var err error
			expected, err = p.Content.Line(r.Anchor.Side, r.Anchor.Line, r.Anchor.EndLine)
			if err != nil {
				return nil, err
			}
		}
		if !SameAnchor(expected, r.Anchor) {
			return nil, fmt.Errorf("评论对应内容已变化，草稿保留；请返回原版本或重新选择位置")
		}
		if d, ok := before.Drafts[r.DraftID]; ok && d.Space == space && SameAnchor(d.Anchor, expected) {
			expected = d.Anchor
		}
		if v.recovered && Working(expected) {
			return nil, fmt.Errorf("请回到工作区重新选择评论位置，原草稿保留")
		}
		r.Anchor = expected
		v.request = r
	}
	if id == "thread.delete" {
		th, ok := before.Threads[r.Target]
		if p.Kind != pagekind.Working || p.Notes.HistoryConfirm() != r.Target || !ok || th.Space != space || !Working(th.Anchor) || th.Anchor.Worktree != "" && th.Anchor.Worktree != p.Location {
			return nil, fmt.Errorf("请在工作区确认删除该历史话题")
		}
		if p.Notes.HistoryConfirmRevision() != th.Revision || r.ExpectedRevision != th.Revision {
			return nil, fmt.Errorf("话题已更新，请重新确认删除")
		}
		row := h.Panel(th.ID)
		if row.Status != "history" && row.Status != "legacy" {
			return nil, fmt.Errorf("原位置尚未确认失效")
		}
		for _, pending := range access.Local.Drafts() {
			if collaboration.DraftBelongsToThread(before, pending, th.ID) {
				return nil, fmt.Errorf("此话题有未保存草稿，不能删除")
			}
		}
		if err := h.Handoff(false); err != nil {
			return nil, err
		}
		if revision, _, _, _ := v.store.Summary(); revision != before.Revision {
			return Resolve(h, id, originalRequest)
		}
	}
	if id == "thread.create" && r.Kind == "commit" && !v.recovered {
		found := p.Commit == r.OID
		if d, ok := before.Drafts[r.DraftID]; ok && d.Space == space && d.Kind == "thread:commit:"+r.OID {
			found = true
		}
		for _, co := range p.Commits {
			found = found || co.OID == r.OID
		}
		if !found {
			return nil, fmt.Errorf("提交不在指定页面的已验证上下文中")
		}
	}
	if id == "collaboration.draft" {
		prefix := p.ID + "/"
		if !strings.HasPrefix(r.DraftID, prefix) {
			return nil, fmt.Errorf("草稿不属于指定页面")
		}
		declaredKind := r.Kind
		r.Kind = strings.TrimPrefix(r.DraftID, prefix)
		canonical, _, err := DraftRequest(before, space, p.ID, r.Kind)
		if err != nil {
			return nil, err
		}
		if _, exists := before.Drafts[r.DraftID]; !exists && canonical.Anchor.Kind == "" && canonical.Kind == "commit" && !p.CommitLoaded(canonical.OID) {
			return nil, fmt.Errorf("提交不在指定页面的已验证上下文中")
		}
		if _, exists := before.Drafts[r.DraftID]; !exists && canonical.Anchor.Kind != "" {
			current := p.Content.Anchor
			if canonical.Anchor.Kind == "line" {
				current, err = p.Content.Line(canonical.Anchor.Side, canonical.Anchor.Line, canonical.Anchor.EndLine)
				if err != nil {
					return nil, err
				}
			}
			if !SameAnchor(current, canonical.Anchor) || r.Anchor.Patch != "" {
				return nil, fmt.Errorf("请先从已读取的位置创建评论草稿")
			}
			r.Anchor, canonical.Anchor = current, current
		}
		// A draft's identifier determines its editor. Typed controls supply
		// some redundant fields for publication. Never silently substitute
		// the canonical object for a different explicit choice.
		if declaredKind != "" && declaredKind != r.Kind && declaredKind != canonical.Kind ||
			r.OID != "" && r.OID != canonical.OID || r.TodoType != "" && r.TodoType != canonical.TodoType {
			return nil, fmt.Errorf("草稿类型或提交与目标不匹配")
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
func publication(store *collaboration.Store, id string, r collaboration.Request, actor collaboration.Actor) (*Change, error) {
	if actor.ClientID == "" || r.Page != "" || r.DraftID != "" || r.Repository == "" ||
		!requests[id].cli {
		return nil, &feature.Rejection{Code: "invalid_target", Message: "无效的后台协作请求"}
	}

	revision, _, _, _ := store.Summary()
	v := &Change{store: store, before: collaboration.State{Revision: revision}, request: r, id: id}
	var err error
	v.next, v.result, v.changed, err = store.Prepare(revision, id, r, actor, false)
	switch {
	case errors.Is(err, collaboration.ErrConflict):
		return nil, &feature.Rejection{Code: "revision_conflict", Message: err.Error()}
	case errors.Is(err, collaboration.ErrRequestKey):
		return nil, &feature.Rejection{Code: "request_key_conflict", Message: err.Error()}
	case err != nil:
		return nil, &feature.Rejection{Code: "invalid_target", Message: err.Error()}
	}
	return v, nil
}
