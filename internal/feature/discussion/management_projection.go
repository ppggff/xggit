package discussion

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/managementview"
	"xggit/internal/repocatalog"
	"xggit/internal/sourceaccess"
)

// ManagementSource is bound only while composing a detached dialog model.
// Origins are read lazily, after sorting the selected drafts.
type ManagementSource struct {
	Session          uint64
	Section          string
	Local            Local
	Filter           func() string
	Origins          func() map[string]string
	Translate, Short func(string) string
}

type Overview struct {
	OwnerKey, MenuToken, NoDrafts, RepoFilter, SelectedClient string
	ShowCredential                                            bool
	Repositories                                              []managementview.RepositoryRow
	Grants                                                    []managementview.GrantRow
	Drafts                                                    []managementview.DraftRow
}

func (m Management) RepoFilter(active func() string) string {
	if space, ok := m.Space(); ok {
		return space
	}
	return active()
}

// Project owns the detached Management snapshot. Overlay recoverable edits
// before both the display and the command-bound selection see it.
func (v ManagementSource) Project(manager Management, state collaboration.State, catalog repocatalog.Catalog) Overview {
	var m Overview
	m.OwnerKey = strconv.FormatUint(v.Session, 10)

	for _, entry := range catalog.Entries {
		source, ok := entry.Sources[entry.DefaultSourceID]
		if !ok {
			continue
		}
		location := sourceaccess.Location(catalog, source)
		m.Repositories = append(m.Repositories, managementview.RepositoryRow{ID: entry.ID, Name: entry.Name, Location: location})
	}
	slices.SortFunc(m.Repositories, func(a, b managementview.RepositoryRow) int {
		if cmp := strings.Compare(a.Name, b.Name); cmp != 0 {
			return cmp
		}
		if cmp := strings.Compare(a.Location, b.Location); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.ID, b.ID)
	})
	if v.Section == "drafts" {
		for id, d := range v.Local.Drafts() {
			state.Drafts[id] = d
		}
		m.RepoFilter = v.Filter()
		if m.RepoFilter != "" {
			m.NoDrafts = v.Translate("当前仓库暂无草稿")
		}
		m.Drafts = v.draftRows(state.Drafts, catalog, m.RepoFilter)
	} else {
		m.SelectedClient = manager.VisibleClient(state)
		for _, grant := range VisibleGrants(state) {
			m.Grants = append(m.Grants, managementview.GrantRow{ID: grant.ID, Name: grant.Name, Mode: grant.Mode, CLIAccess: grant.Permission, Repositories: grant.Repositories, Version: strconv.FormatUint(grant.Revision, 10), Disabled: grant.Disabled})
		}
		m.ShowCredential = true
	}
	// Native menus are rebuilt when chosen. Bind the visible order and current target.
	m.MenuToken = cmdkernel.Key([]any{m.OwnerKey, v.Section, m.RepoFilter, m.Repositories, m.SelectedClient, m.Grants})

	return m
}
func (v ManagementSource) draftRows(drafts map[string]collaboration.Draft, catalog repocatalog.Catalog, filter string) []managementview.DraftRow {
	items := OrderedDrafts(drafts, filter)
	origins := v.Origins()
	rows := make([]managementview.DraftRow, 0, len(items))
	for _, d := range items {
		origin := origins[d.Space+"\x00"+d.Page]
		if origin == "" {
			origin = v.Translate("页面已关闭")
		}
		entry := catalog.Entries[d.Space]
		repo, location := entry.Name, entry.Name
		if repo == "" {
			repo, location = d.Space, d.Space
		}
		if source, ok := entry.Sources[entry.DefaultSourceID]; ok {
			location += " · " + sourceaccess.Location(catalog, source)
		}
		target := d.Anchor.Path
		if d.Anchor.Line > 0 && target != "" {
			target += fmt.Sprintf(":%d", d.Anchor.Line)
		}
		if d.Anchor.OID != "" {
			if target != "" {
				target += " · "
			}
			target += v.Short(d.Anchor.OID)
		}
		if target == "" {
			target = v.Translate(draftLabel(d))
		}
		rows = append(rows, managementview.DraftRow{ID: d.ID, Target: target, Origin: origin, RepoName: repo, RepoLocation: location,
			Title: strings.TrimSpace(d.Title), Body: strings.TrimSpace(d.Body), Preview: strings.TrimSpace(d.Title + " " + d.Body), Updated: time.UnixMilli(d.Updated).Format("01-02 15:04"), Version: strconv.FormatInt(d.Updated, 10)})
	}
	return rows
}

func draftLabel(d collaboration.Draft) string {
	if d.Anchor.Kind != "" {
		return collaboration.AnchorTag(d.Anchor.Kind)
	}
	if strings.HasPrefix(d.Kind, "anchor:") {
		return "评论草稿"
	}
	if strings.HasPrefix(d.Kind, "reply") {
		return "回复草稿"
	}
	if strings.HasPrefix(d.Kind, "comment:") {
		return "编辑评论"
	}
	if strings.HasPrefix(d.Kind, "thread:commit:") {
		return "提交评论"
	}
	if strings.HasPrefix(d.Kind, "thread:todo:") {
		return "Todo 评论"
	}
	return "Todo 草稿"
}

// Settle consumes only a terminal catalog activation. Leaving the drafts
// tab abandons restoration without touching the command result.
func (m Management) Settle(section func() string, result func(string) (string, bool, error)) (Management, *Opening, error) {
	pending := m.Opening()
	if pending == nil {
		return m, nil, nil
	}
	if section() != "drafts" {
		return m.Cleared(), nil, nil
	}
	status, ok, err := result(pending.Request)
	if ok && (status == "pending" || status == "running" || status == "accepted") {
		return m, nil, nil
	}
	m = m.Cleared()
	if !ok || status != "completed" {
		if err == nil {
			err = fmt.Errorf("仓库未能打开，草稿仍在")
		}
		return m, nil, err
	}
	return m, pending, nil
}

func (v Opening) Resume(available bool, space func() string, snapshot func() collaboration.State, local Local) (collaboration.Draft, error) {
	if !available || space() != v.Draft.Space {
		return collaboration.Draft{}, fmt.Errorf("当前仓库已变化，未恢复草稿")
	}
	d, ok := v.LiveDraft(snapshot(), local)
	if !ok {
		return collaboration.Draft{}, fmt.Errorf("草稿已变化，请重新确认")
	}
	return d, nil
}
