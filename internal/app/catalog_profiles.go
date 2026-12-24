package app

import (
	"fmt"
	"strconv"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/feature/connections"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// sharedProfiles gives the connections the catalog that keeps their profiles and
// the window that edits them.
type sharedProfiles struct{ a *App }

func (s sharedProfiles) Store() *repocatalog.Store { return s.a.catalog.store }
func (s sharedProfiles) Unavailable() string       { return s.a.catalogChangeDisabled() }
func (s sharedProfiles) Slot() *cmdexec.Slot       { return &s.a.catalog.job }
func (s sharedProfiles) Token() string             { return s.a.catalogPanelToken() }
func (s sharedProfiles) Verifying(fromWindow bool) { s.a.catalog.fromPanel = fromWindow }

// Editing leaves out the query, the order, the list and other drafts: they do
// not belong to a command about this profile.
func (s sharedProfiles) Editing(kind, target string) connections.Editing {
	a, panel := s.a, s.a.catalog.panel
	draft, exists := panel.ProfileDrafts[connectionform.Key(kind, target)]
	shownKind, shown := a.activeProfileDraft()
	section := map[string]string{connections.Connection: "connections", connections.Execution: "executions"}[kind]
	return connections.Editing{Open: panel.Open, Shown: panel.Open && panel.Section == section && shownKind == kind && shown == target, Key: cmdkernel.Key(struct {
		Open              bool
		Section, Selected string
		Exists            bool
		Draft             *connectionform.Draft
	}{panel.Open, panel.Section, panel.ProfileSelected, exists, draft})}
}

func (s sharedProfiles) SyncGit(executable string) (before, after repocatalog.Catalog, err error) {
	a := s.a
	before = a.catalog.store.Snapshot()
	if current, ok := before.Executions[repocatalog.LocalDefaultExecution]; ok && current.Git == executable {
		return before, before, nil
	}
	if err := a.catalog.store.Update(before.Revision, nil, func(c *repocatalog.Catalog) error { return c.SetApplicationGit(executable) }); err != nil {
		a.catalogFailure(err)
		return before, before, err
	}
	if a.error == a.catalog.message {
		a.error = ""
	}
	a.catalog.message, a.catalog.err = "", ""
	return before, a.catalog.store.Snapshot(), nil
}

// Settle drops the draft that has been used up and selects what was saved, or a
// new profile in place of the removed one.
func (s sharedProfiles) Settle(v connections.Settlement) ([]cmdkernel.Effect, func()) {
	a, panel := s.a, &s.a.catalog.panel
	key, selected := connectionform.Key(v.Kind, v.Target), panel.ProfileSelected
	if v.Saved != "" {
		selected = connectionform.Key(v.Kind, v.Saved)
	} else if selected == key {
		selected = connectionform.Key(v.Kind, connectionform.NewProfile)
	}
	next, drafts := panel.State, cloneProfileDrafts(panel.ProfileDrafts)
	next.ProfileSelected = selected
	delete(drafts, key)
	before := catalogPanelFact(panel.State, panel.Drafts, panel.ProfileDrafts, a.catalog.panelEpoch)
	after := catalogPanelFact(next, panel.Drafts, drafts, a.catalog.panelEpoch+1)
	changed := func() { a.navigator.dirty = true }
	if !v.Owned || before.Key == after.Key {
		return nil, changed
	}
	return []cmdkernel.Effect{{Kind: "catalog.panel.changed", Before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&after)}}}}, func() {
		a.catalog.inputSession++
		delete(panel.ProfileDrafts, key)
		panel.ProfileSelected = selected
		a.catalog.panelEpoch++
		changed()
	}
}

// catalogChangeDisabled is why nothing may change the catalog now, or "".
func (a *App) catalogChangeDisabled() string {
	if a.closing {
		return "应用正在关闭"
	}
	if a.catalog.store == nil || a.catalog.err != "" {
		return "仓库目录不可用"
	}
	if a.catalog.job.Busy {
		return "请等待仓库验证结束，或关闭管理窗口取消"
	}
	if a.openJob.Busy || len(a.openQueue) > 0 {
		return "请等待仓库读取结束"
	}
	return ""
}

func (a *App) profileDraftFor(kind, target string) *connectionform.Draft {
	target = connectionform.Target(target)
	p := &a.catalog.panel
	if p.ProfileDrafts == nil {
		p.ProfileDrafts = map[string]*connectionform.Draft{}
	}
	key := connectionform.Key(kind, target)
	if d := p.ProfileDrafts[key]; d != nil {
		return d
	}
	d := a.initialProfileDraft(kind, target)
	p.ProfileDrafts[key] = &d
	return &d
}

func (a *App) initialProfileDraft(kind, target string) connectionform.Draft {
	if a.catalog.store == nil {
		return connectionform.NewDraft(repocatalog.Catalog{}, kind, target)
	}
	return connectionform.NewDraft(a.catalog.store.Snapshot(), kind, target)
}

func (a *App) resolveCatalogProfiles(d catalogDraft) (catalogDraft, error) {
	if a.catalog.store == nil {
		return d, fmt.Errorf("仓库目录不可用")
	}
	c := a.catalog.store.Snapshot()
	if d.Connection != "" {
		p, ok := c.Connections[d.Connection]
		if !ok || d.Kind != "ssh-git" {
			return d, fmt.Errorf("连接配置不适用于此来源")
		}
		d.Host, d.User, d.Port = p.Host, p.User, ""
		if p.Port > 0 {
			d.Port = strconv.Itoa(p.Port)
		}
	}
	if d.Execution != "" {
		p, ok := c.Executions[d.Execution]
		if !ok || string(p.Backend) != d.Kind {
			return d, fmt.Errorf("执行配置不适用于此来源")
		}
		d.Git, d.Python, d.Adapter = p.Git, p.Python, p.Adapter
		if p.ID == repocatalog.LocalDefaultExecution {
			d.Git = ""
		} else if p.Backend == repocatalog.LocalGit && d.Git == "" {
			d.Git = "git"
		}
	}
	return d, nil
}

func (a *App) installCandidateProfiles(c *repocatalog.Catalog, d catalogDraft, exec gitread.Executor) (string, string, error) {
	execution, connection := d.Execution, d.Connection
	if d.Kind == "ssh-git" && connection == "" {
		connection, _ = repocatalog.LegacyConnectionIDs(exec.SSH.ID())
		if _, ok := c.Connections[connection]; !ok {
			c.Connections[connection] = repocatalog.ConnectionProfile{ID: connection, Name: exec.SSH.Host, Host: exec.SSH.Host, User: exec.SSH.User, Port: exec.SSH.Port}
		}
	}
	if execution == "" {
		execution = repocatalog.LocalDefaultExecution
		if d.Kind == "ssh-git" || d.Git != "" {
			p := repocatalog.ExecutionProfile{Name: "Git", Backend: repocatalog.LocalGit, Adapter: "local", Git: exec.Executable}
			if d.Kind == "ssh-git" {
				p.Backend, p.Adapter, p.Git, p.Python = repocatalog.SSHGit, exec.SSH.EffectiveAdapter(), exec.SSH.Git, exec.SSH.Python
			}
			execution = c.InternExecution(p)
		}
	}
	p, ok := c.Executions[execution]
	if !ok || string(p.Backend) != d.Kind {
		return "", "", fmt.Errorf("执行配置不适用于此来源")
	}
	return execution, connection, nil
}
