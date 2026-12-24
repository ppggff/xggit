package app

import (
	"encoding/json"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"xggit/internal/catalogstate"
	"xggit/internal/connectionform"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
	"xggit/internal/stdwidgets"
)

type catalogDraft struct {
	Baseline                                                        string
	Connection, Execution                                           string
	Kind, Path, Name, Group, Host, User, Port, Git, Python, Adapter string
	Favorite                                                        bool
}
type catalogPanelState struct {
	catalogstate.State
	ProfileDrafts      map[string]*connectionform.Draft
	Drafts             map[string]*catalogDraft
	Position           stdwidgets.ListPosition
	ScrollX, ScrollY   float32
	interactionError   string // Component feedback only; never saved or used as business input.
	interactionRequest string // Component-only reference to an admitted command's read-only result.
}

func catalogSessionKey(ref repocatalog.Reference) string { return ref.EntryID + "/" + ref.SourceID }

func (a *App) catalogLookup(location string) (repocatalog.Reference, bool) {
	if a.catalog.store == nil {
		return repocatalog.Reference{}, false
	}
	if ref, ok := a.catalog.store.ResolveFirst(location); ok {
		return ref, true
	}
	// A direct mapping takes priority even if one was installed while
	// finding the session for an unregistered worktree or page.
	for _, s := range a.sessions.All() {
		for _, w := range s.worktrees {
			if s.repo.At(w.Path) == location {
				return a.catalog.store.ResolveFirst(location, s.repo.Identity())
			}
		}
		for _, p := range s.pages.All() {
			if p.repo.Location() == location {
				return a.catalog.store.ResolveFirst(location, s.repo.Identity())
			}
		}
	}
	return repocatalog.Reference{}, false
}
func (a *App) catalogExecutor(location string) (gitread.Executor, bool) {
	ref, ok := a.catalogLookup(location)
	if !ok {
		return gitread.Executor{}, false
	}
	c := a.catalog.store.Snapshot()
	executor, err := catalogSourceExecutor(c, ref, a.gitExecutor())
	return executor, err == nil
}

// The execution layer resolves an explicit source/profile snapshot. Callers
// supply their admitted application default rather than borrowing a later one.
func catalogSourceExecutor(c repocatalog.Catalog, ref repocatalog.Reference, applicationDefault gitread.Executor) (gitread.Executor, error) {
	e := c.Entries[ref.EntryID]
	s, ok := e.Sources[ref.SourceID]
	if !ok {
		return gitread.Executor{}, fmt.Errorf("仓库来源不存在")
	}
	p, ok := c.Executions[s.ExecutionID]
	if !ok || p.Backend != s.Kind {
		return gitread.Executor{}, fmt.Errorf("执行配置不适用于此来源")
	}
	if s.Kind == repocatalog.LocalGit {
		if p.ID == repocatalog.LocalDefaultExecution {
			return applicationDefault, nil
		}
		return gitread.Executor{Executable: p.Git}, nil
	}
	if s.Kind != repocatalog.SSHGit || s.SSH == nil {
		return gitread.Executor{}, fmt.Errorf("无效仓库来源类型")
	}
	conn, ok := c.Connections[s.SSH.ConnectionID]
	if !ok {
		return gitread.Executor{}, fmt.Errorf("连接配置不存在")
	}
	return gitread.Executor{SSH: gitread.SSHConfig{Host: conn.Host, User: conn.User, Port: conn.Port, Git: p.Git, Python: p.Python, Adapter: p.Adapter}}, nil
}
func (a *App) catalogLocation(key string) (string, repocatalog.Reference, error) {
	if a.catalog.store == nil {
		return "", repocatalog.Reference{}, fmt.Errorf("仓库目录不可用")
	}
	c := a.catalog.store.Snapshot()
	ref, _, s, err := c.Lookup(key)
	if err != nil {
		return "", ref, err
	}
	return catalogSourceLocation(c, s), ref, nil
}
func catalogSourceLocation(c repocatalog.Catalog, s repocatalog.Source) string {
	if s.Local != nil {
		return s.Local.Path
	}
	conn := c.Connections[s.SSH.ConnectionID]
	ep := gitread.SSHConfig{Host: conn.Host, User: conn.User, Port: conn.Port}
	return ep.Location(s.SSH.Path)
}
func (a *App) syncCatalogNames() {
	if a.catalog.store == nil {
		return
	}
	c := a.catalog.store.Snapshot()
	for _, s := range a.sessions.All() {
		s.displayName = ""
		if ref, ok := c.Resolve(s.repo.Identity()); ok {
			e := c.Entries[ref.EntryID]
			if e.Managed {
				s.displayName = e.Name
			}
		}
	}
	a.navigator.dirty = true
}
func (a *App) catalogEntries() []repocatalog.Entry {
	if a.catalog.store == nil {
		return nil
	}
	return catalogEntriesFor(a.catalog.store.Snapshot(), a.catalog.panel.Query, a.catalog.panel.Mode)
}
func catalogEntriesFor(c repocatalog.Catalog, query, mode string) []repocatalog.Entry {
	values := make([]catalogstate.Entry, 0, len(c.Entries))
	for _, e := range c.Entries {
		values = append(values, catalogstate.Entry{ID: e.ID, Name: e.Name, Group: e.Group, Location: c.SourceDisplay(e.Sources[e.DefaultSourceID]), Favorite: e.Favorite, Archived: e.Archived, Order: e.Order, LastOpened: e.LastOpened})
	}
	ids := catalogstate.Visible(values, query, mode, c.Sort)
	entries := make([]repocatalog.Entry, 0, len(ids))
	for _, id := range ids {
		entries = append(entries, c.Entries[id])
	}
	return entries
}
func (a *App) catalogDraftFor(key string) *catalogDraft {
	key = a.catalogDraftKey(key)
	p := &a.catalog.panel
	if p.Drafts == nil {
		p.Drafts = map[string]*catalogDraft{}
	}
	if draft := p.Drafts[key]; draft != nil {
		draft.Baseline = normalizeCatalogBaseline(draft.Baseline)
		if draft.Baseline == "" && key != "new" {
			fresh := a.initialCatalogDraft(key)
			draft.Baseline = catalogTargetKey(fresh)
		}
		return draft
	}
	d := a.initialCatalogDraft(key)
	p.Drafts[key] = &d
	return &d
}

// Build a candidate without creating a saved draft or migrating input keys.
func (a *App) initialCatalogDraft(key string) catalogDraft {
	d := catalogDraft{Kind: "local-git", Python: "python3", Adapter: "ssh-native"}
	if key != "new" && a.catalog.store != nil {
		c := a.catalog.store.Snapshot()
		if _, e, s, err := c.Lookup(key); err == nil {
			d.Connection, d.Execution = "", s.ExecutionID
			if s.SSH != nil {
				d.Connection = s.SSH.ConnectionID
			}
			d.Name, d.Group, d.Favorite, d.Kind = e.Name, e.Group, e.Favorite, string(s.Kind)
			p := c.Executions[s.ExecutionID]
			d.Git, d.Python, d.Adapter = p.Git, p.Python, p.Adapter
			if s.Local != nil {
				d.Path = s.Local.Path
				if p.ID == repocatalog.LocalDefaultExecution {
					d.Git = ""
				} else if p.Git == "" {
					d.Git = "git"
				}
			} else {
				conn := c.Connections[s.SSH.ConnectionID]
				d.Path, d.Host, d.User = s.SSH.Path, conn.Host, conn.User
				if conn.Port > 0 {
					d.Port = fmt.Sprint(conn.Port)
				}
			}
		}
	}
	d.Baseline = catalogTargetKey(d)
	return d
}
func (a *App) catalogInteractionError() string {
	p := &a.catalog.panel
	if p.interactionError != "" {
		return p.interactionError
	}
	if p.interactionRequest != "" {
		// UICommandResult also computes UIState's current token. This scalar
		// projection is itself part of UIState, so read the owned terminal result
		// directly rather than recursively asking for a complete UI result.
		if execution := a.commands.executions[p.interactionRequest]; execution != nil {
			result := execution.Kernel.Result
			if result.Status == "failed" && result.Error != nil {
				return result.Error.Message
			}
		}
	}
	return ""
}

func catalogDraftArguments(d *catalogDraft) map[string]any {
	adapter := d.Adapter
	if d.Kind == "local-git" {
		adapter = "local"
	}
	return map[string]any{"kind": d.Kind, "path": d.Path, "name": d.Name, "group": d.Group, "favorite": d.Favorite, "host": d.Host, "user": d.User, "port": d.Port, "git": d.Git, "python": d.Python, "adapter": adapter, "connection": d.Connection, "execution": d.Execution}
}
func catalogName(e repocatalog.Entry) string {
	if e.Name != "" && e.Name != ".git" {
		return e.Name
	}
	s := e.Sources[e.DefaultSourceID]
	if s.Local != nil {
		name := filepath.Base(s.Local.Path)
		if name == ".git" {
			return filepath.Base(filepath.Dir(s.Local.Path))
		}
		return name
	}
	if s.SSH != nil {
		return path.Base(strings.TrimSuffix(s.SSH.Path, "/.git"))
	}
	return e.ID
}

// Welcome/navigation use saved ordering without inheriting the manager's search.
func (a *App) catalogHomeEntries() []repocatalog.Entry {
	if a.catalog.store == nil {
		return nil
	}
	return catalogEntriesFor(a.catalog.store.Snapshot(), "", "normal")
}

// Drafts belong to a source, including when selected through its entry alias.
func (a *App) catalogDraftKey(key string) string {
	if key == "new" || key == "" || a.catalog.store == nil {
		return key
	}
	ref, ok := a.catalog.store.Snapshot().Resolve(key)
	if !ok {
		return key
	}
	canonical := ref.SourceID
	if canonical != key {
		p := &a.catalog.panel
		if old := p.Drafts[key]; old != nil && p.Drafts[canonical] == nil {
			p.Drafts[canonical] = old
			delete(p.Drafts, key)
			a.installCatalogInputRenames([]catalogInputRename{{"catalog/" + key + "/", "catalog/" + canonical + "/"}})
		}
	}
	return canonical
}
func (a *App) discardCatalogDraft(key string) {
	canonical := a.catalogDraftKey(key)
	delete(a.catalog.panel.Drafts, canonical)
	delete(a.catalog.panel.Drafts, key)
}

func catalogTargetKey(d catalogDraft) string {
	if d.Connection != "" {
		d.Host, d.User, d.Port = "", "", ""
	}
	if d.Execution != "" {
		d.Git, d.Python, d.Adapter = "", "", ""
	}
	data, _ := json.Marshal([]string{d.Kind, d.Path, d.Connection, d.Host, d.User, d.Port, d.Execution, d.Git, d.Python, catalogAdapterKey(d)})
	return string(data)
}
func sameCatalogDraft(a, b catalogDraft) bool {
	a.Baseline, b.Baseline = "", ""
	// The native submitter encodes a local source's adapter as local. A new
	// draft retains its SSH default for a future kind switch; that inactive
	// adapter is not a different local submission or a foreign raw draft.
	if a.Kind == "local-git" && b.Kind == "local-git" {
		a.Adapter, b.Adapter = "", ""
	}
	return a == b
}

func catalogAdapterKey(d catalogDraft) string {
	if d.Kind != "ssh-git" || d.Execution != "" {
		return ""
	}
	return (gitread.SSHConfig{Adapter: d.Adapter}).EffectiveAdapter()
}
func normalizeCatalogBaseline(value string) string {
	var parts []string
	if json.Unmarshal([]byte(value), &parts) == nil && len(parts) == 9 {
		adapter := ""
		if parts[0] == "ssh-git" && parts[6] == "" {
			adapter = "ssh-helper"
		}
		parts = append(parts, adapter)
		data, _ := json.Marshal(parts)
		return string(data)
	}
	return value
}
