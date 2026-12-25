package app

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
)

func (a *App) resolveCollaborationManagement(id string, r collaboration.Request) (*collaborationIntent, error) {
	if a.collaboration.actor != nil {
		return nil, fmt.Errorf("外部客户端不能管理授权或草稿")
	}
	store := a.collaboration.store
	summary := store.Management()
	v := &collaborationIntent{store: store, id: id, request: r, local: true, before: collaboration.State{Revision: summary.Revision}}
	if a.catalog.Store() == nil {
		return nil, fmt.Errorf("仓库目录不可用")
	}
	catalog := a.catalog.Store().Snapshot()
	switch id {
	case "collaboration.management":
		if a.managementDestination() != r.Kind {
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
		if pending, exists := a.collaboration.pending[r.DraftID]; exists {
			d, ok = pending, true
		}
		if !ok || d.Space != r.Repository || uint64(d.Updated) != r.ExpectedRevision {
			return nil, fmt.Errorf("草稿已变化，请重新确认")
		}
		for _, s := range a.sessions.All() {
			if a.collaborationSpace(s) != d.Space {
				continue
			}
			for _, p := range s.pages.All() {
				if p.id != d.Page {
					continue
				}
				if input, mounted := a.captureCollaborationInput(s, p); mounted && input.Request.DraftID == d.ID &&
					(input.Composing || input.Queued || input.Request.Body != input.BeforeBody || input.Request.Title != input.BeforeTitle) {
					return nil, fmt.Errorf("草稿仍有未交接的输入，请先结束编辑并重新确认")
				}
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

func (a *App) applyPagelessCollaboration(e *cmdexec.Execution, v *collaborationIntent) error {
	if !e.Kernel.Running() {
		return cmdkernel.ErrClosed
	}
	before := cmdkernel.Target{Path: v.request.Repository, Revision: strconv.FormatUint(v.before.Revision, 10)}
	after := before
	if v.changed {
		if err := v.store.Commit(v.before.Revision, v.next); err != nil {
			return err
		}
		after.Revision = strconv.FormatUint(v.before.Revision+1, 10)
		after.ObjectIDs = []string{v.result.ID}
	}
	err := e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: "collaboration.applied", Before: before, After: after}}, func() cmdkernel.StateToken {
		switch v.id {
		case "collaboration.management":
			if v.managementSection == "drafts" {
				a.managementDraftSpace = v.request.Target
				a.managementDraftSpaceSet = true
			} else {
				a.managementClientID = v.request.Target
			}
		case "collaboration.client":
			if v.request.Kind == "create" {
				a.managementClientID = v.result.ID
				a.collaboration.secret, a.collaboration.secretClient = v.secret, v.result.ID
			} else if v.request.Kind == "delete" || v.request.Kind == "disable" {
				if a.collaboration.secretClient == v.result.ID {
					a.collaboration.secret, a.collaboration.secretClient = "", ""
				}
			}
		case "collaboration.draft.discard":
			id := v.request.DraftID
			delete(a.collaboration.pending, id)
			for _, s := range a.sessions.All() {
				if a.collaborationSpace(s) != v.request.Repository {
					continue
				}
				for _, p := range s.pages.All() {
					if p.collaboration.Editing != "" && p.id+"/"+p.collaboration.Editing == id {
						p.finishEditor("")
					}
				}
			}
		}
		return a.uiStateToken()
	})
	if err == nil {
		e.Result.Data = v.result
	}
	return err
}
