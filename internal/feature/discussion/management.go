package discussion

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"xggit/internal/collaboration"
)

func management(h Host, access Environment, id string, r collaboration.Request) (*Change, error) {
	if access.Actor != nil {
		return nil, fmt.Errorf("外部客户端不能管理授权或草稿")
	}
	store := access.Store
	summary := store.Management()
	v := &Change{store: store, id: id, request: r, local: true, before: collaboration.State{Revision: summary.Revision}}
	if access.Catalog == nil {
		return nil, fmt.Errorf("仓库目录不可用")
	}
	catalog := access.Catalog.Snapshot()
	switch id {
	case "collaboration.management":
		if access.Destination != r.Kind {
			return nil, fmt.Errorf("协作管理页面已变化")
		}
		switch r.Kind {
		case "drafts":
			if _, ok := catalog.Entries[r.Target]; r.Target != "" && !ok {
				return nil, fmt.Errorf("仓库不存在")
			}
		case "grants":
			if grant, ok := summary.Grants[r.Target]; !ok || grant.Revoked {
				return nil, fmt.Errorf("客户端不存在")
			}
		default:
			return nil, fmt.Errorf("无效协作管理页面")
		}
		v.managementSection = r.Kind
		return v, nil
	case "collaboration.draft.discard":
		d, ok := summary.Drafts[r.DraftID]
		if pending, exists := access.Local.Pending(r.DraftID); exists {
			d, ok = pending, true
		}
		if !ok || d.Space != r.Repository || uint64(d.Updated) != r.ExpectedRevision {
			return nil, fmt.Errorf("草稿已变化，请重新确认")
		}
		for editor := range h.Editors(d.Space) {
			if input := editor.Input; editor.Page == d.Page && input != nil && input.Request.DraftID == d.ID && input.Unfinished() {
				return nil, fmt.Errorf("草稿仍有未交接的输入，请先结束编辑并重新确认")
			}
		}
		var err error
		v.next, v.result, v.changed, err = store.Prepare(summary.Revision, id, r, collaboration.Actor{ID: "local-user", Kind: "user"}, true)
		return v, err
	}
	state := store.Snapshot()
	if state.Revision != summary.Revision {
		return nil, collaboration.ErrConflict
	}
	grant, exists := state.Grants[r.Target]
	if r.Kind != "create" && (!exists || grant.Revoked || grant.Revision != r.ExpectedRevision) {
		return nil, fmt.Errorf("客户端授权已变化，请重新确认")
	}
	// Explicitly managed legacy credentials keep the same identity and key.
	// Clearing Space also makes an older binary fail closed for this record.
	if exists && grant.ScopeMode == "" && r.Kind != "create" {
		if grant.StatusWrite {
			grant.StatusSpace = grant.Space
		}
		grant.ScopeMode, grant.Scope, grant.Space = "selected", grant.Space, ""
	}
	switch r.Kind {
	case "create":
		name := strings.TrimSpace(r.Title)
		if name == "" || len(name) > 128 {
			return nil, fmt.Errorf("请输入不超过 128 字节的客户端名称")
		}
		v.secret = collaboration.ID() + collaboration.ID()
		grant = collaboration.Grant{ID: collaboration.ID(), Name: name, Hash: collaboration.Hash(v.secret), ScopeMode: "selected", CLIAccess: collaboration.CLIRead}
	case "scope":
		if r.Status != "selected" && r.Status != "all" {
			return nil, fmt.Errorf("无效仓库范围")
		}
		ids := strings.Fields(r.Body)
		slices.Sort(ids)
		ids = slices.Compact(ids)
		for _, repo := range ids {
			if _, ok := catalog.Entries[repo]; !ok {
				return nil, fmt.Errorf("仓库范围已变化，请重新选择")
			}
		}
		grant.ScopeMode, grant.Scope = r.Status, strings.Join(ids, " ")
		switch r.Source {
		case "":
		case "none":
			grant.CLIAccess = ""
		case collaboration.CLIRead, collaboration.CLICollaborate:
			grant.CLIAccess = r.Source
		default:
			return nil, fmt.Errorf("无效 CLI 权限")
		}
	case "disable":
		grant.Disabled = true
	case "enable":
		grant.Disabled = false
	case "delete":
		delete(state.Grants, grant.ID)
	default:
		return nil, fmt.Errorf("无效客户端操作")
	}
	grant.Revision++
	if r.Kind != "delete" {
		state.Grants[grant.ID] = grant
	}
	v.next, v.changed = state, true
	v.result = collaboration.Result{ID: grant.ID, Revision: grant.Revision, Kind: "grant"}
	return v, nil
}

func (v *Change) prepareGrant() (*Change, error) {
	id, r, before, space := v.id, v.request, v.before, v.request.Repository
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
