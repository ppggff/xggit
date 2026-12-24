package app

import (
	"cmp"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/feature/connections"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

type repositoryBrowser struct {
	open, hidden     bool
	missingSelection bool
	session          uint64
	source           string
	cfg              gitread.SSHConfig
	directory        gitread.RepositoryDirectories
	address          string
	query            string
	selected         string
	order            string
	catalog          *catalogBrowserTarget
}

type repositoryBrowserVisit struct {
	Source string
	Path   string
}

type browserSource struct {
	id, label string
	cfg       gitread.SSHConfig
}

type UIRepositoryBrowser struct {
	Ready            bool   `json:"ready"`
	MissingSelection bool   `json:"missingSelection,omitempty"`
	Target           string `json:"target,omitempty"`

	Catalog    string                        `json:"catalogDraft,omitempty"`
	Open       bool                          `json:"open"`
	Busy       bool                          `json:"busy"`
	Source     string                        `json:"source"`
	Path       string                        `json:"path"`
	Address    string                        `json:"address"`
	Query      string                        `json:"query"`
	Selected   string                        `json:"selected"`
	ShowHidden bool                          `json:"showHidden"`
	Sort       string                        `json:"sort"`
	History    []string                      `json:"history"`
	Names      []string                      `json:"names"`
	Entries    []gitread.RepositoryDirectory `json:"entries"`
	Error      string                        `json:"error,omitempty"`
	Token      string                        `json:"token,omitempty"`
}

func (a *App) repositoryBrowserSources() []browserSource {
	sources := []browserSource{{id: "local", label: a.tr("本地")}}
	if pick := a.repoBrowser.catalog; pick != nil && pick.custom.cfg.Host != "" {
		sources = append(sources, pick.custom)
	}
	profiles := map[string]gitread.SSHConfig{}
	saved := connections.Known(a.prefs.SSHProfiles)
	for _, cfg := range saved {
		profiles[cfg.ID()] = cfg
	}
	seen := map[string]bool{}
	if a.catalog.store != nil {
		catalog := a.catalog.store.Snapshot()
		for _, id := range repocatalog.SortedIDs(catalog.Connections) {
			p := catalog.Connections[id]
			cfg := gitread.SSHConfig{Host: p.Host, User: p.User, Port: p.Port, Adapter: "ssh-native"}
			if existing, ok := profiles[cfg.ID()]; ok {
				cfg = existing
			}
			label := strings.TrimSuffix(cfg.ID(), "/")
			if p.Name != "" {
				label = p.Name + " · " + label
			}
			sources = append(sources, browserSource{"saved:" + id, label, cfg})
			seen[cfg.ID()] = true
		}
	}
	for _, cfg := range saved {
		if !seen[cfg.ID()] {
			sources = append(sources, browserSource{cfg.ID(), strings.TrimSuffix(cfg.ID(), "/"), cfg})
		}
	}
	return sources
}

func (b repositoryBrowser) visibleEntries() []gitread.RepositoryDirectory {
	query := strings.ToLower(strings.TrimSpace(b.query))
	var entries []gitread.RepositoryDirectory
	for _, entry := range b.directory.Entries {
		if (b.hidden || !strings.HasPrefix(entry.Name, ".")) && strings.Contains(strings.ToLower(entry.Name), query) {
			entries = append(entries, entry)
		}
	}
	return entries
}

func (b repositoryBrowser) contains(name string) bool {
	if name == ".." {
		return b.hasParent()
	}
	return (b.hidden || !strings.HasPrefix(name, ".")) &&
		strings.Contains(strings.ToLower(name), strings.ToLower(strings.TrimSpace(b.query))) &&
		slices.ContainsFunc(b.directory.Entries, func(entry gitread.RepositoryDirectory) bool { return entry.Name == name })
}

func (b repositoryBrowser) hasParent() bool {
	return b.directory.Path != "" && filepath.Dir(b.directory.Path) != b.directory.Path
}

func (b repositoryBrowser) sortOrder() string {
	if b.order == "" {
		return "name-asc"
	}
	return b.order
}

func sortRepositoryBrowserEntries(entries []gitread.RepositoryDirectory, order string) {
	slices.SortFunc(entries, func(a, b gitread.RepositoryDirectory) int {
		if order == "modified-asc" || order == "modified-desc" {
			if (a.Modified == 0) != (b.Modified == 0) {
				if a.Modified == 0 {
					return 1
				}
				return -1
			}
			if a.Modified != b.Modified {
				if order == "modified-desc" {
					return cmp.Compare(b.Modified, a.Modified)
				}
				return cmp.Compare(a.Modified, b.Modified)
			}
		}
		byName := cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		if byName == 0 {
			byName = cmp.Compare(a.Name, b.Name)
		}
		if order == "name-desc" {
			return -byName
		}
		return byName
	})
}

func (a *App) repositoryBrowserToken() string {
	if !a.repoBrowser.open {
		return ""
	}
	return fmt.Sprintf("browse:%s:%d:%d", a.commandRun(), a.repoBrowser.session, a.chooseJob.Seq)
}

func (a *App) repositoryBrowserState() UIRepositoryBrowser {
	b := a.repoBrowser
	if !b.open {
		return UIRepositoryBrowser{}
	}
	entries := b.visibleEntries()
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name
	}
	var catalog string
	if b.catalog != nil {
		catalog = b.catalog.key
	}
	target, ready := a.repositoryBrowserSelection()
	if b.catalog != nil && !a.catalogBrowserCurrent(b.catalog) {
		target, ready = "", false
	}
	return UIRepositoryBrowser{Open: true, Ready: ready, Target: target, MissingSelection: b.missingSelection, Busy: a.chooseJob.Busy, Source: b.source, Path: b.directory.Path, Address: b.address, Query: b.query, Catalog: catalog,
		Selected: b.selected, ShowHidden: b.hidden, Sort: b.sortOrder(), History: a.repositoryBrowserHistory(b), Entries: entries, Names: names, Error: a.chooseJob.Err, Token: a.repositoryBrowserToken()}
}

func (b repositoryBrowser) target() cmdkernel.Target {
	return cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(&feature.PanelSummary{Panel: "repository-browser", Visible: b.open, Session: b.session, Selected: b.source, Count: len(b.directory.Entries)})}}
}

func (a *App) loadRepositoryBrowser(e *cmdexec.Execution, directory string) {
	active := a.repoBrowser
	executor := gitread.Executor{SSH: active.cfg}
	a.taskWithExecutor(&a.chooseJob, active.cfg.Location(directory), "browse-repository-directories", &executor, func(ctx context.Context) (func(), error) {
		result, err := gitread.BindingFromContext(ctx).RepositoryDirectories(ctx, directory)
		if err != nil {
			return nil, err
		}
		return func() {
			before := a.repoBrowser
			if !before.open || before.session != active.session || before.source != active.source {
				return
			}
			next := before
			sortRepositoryBrowserEntries(result.Entries, next.sortOrder())
			next.directory = result
			if before.address == active.address {
				next.address = result.Path
			}
			if result.Path != before.directory.Path {
				next.query, next.selected, next.missingSelection = "", "", false
			} else if next.selected != "" && !next.contains(next.selected) {
				// Do not let a removed child silently become an open of its parent.
				next.selected, next.missingSelection = "", true
			}
			if err := a.publishRepositoryBrowser(e, "repository.browse.loaded", next); err != nil {
				e.Fail("repository_browser_publication", err.Error())
				return
			}
			if err := a.recordRepositoryBrowserVisit(e, next); err != nil {
				a.chooseJob.Err = fmt.Sprintf("%s: %v", a.tr("保存路径历史失败"), err)
				e.Fail("repository_browser_history", a.chooseJob.Err)
			}
		}, nil
	})
}

func (b repositoryBrowser) historySource() string {
	if b.cfg.Host == "" {
		return "local"
	}
	return b.cfg.ID()
}

func (a *App) repositoryBrowserHistory(b repositoryBrowser) []string {
	source := b.historySource()
	var paths []string
	for _, visit := range a.prefs.RepositoryBrowserHistory {
		if visit.Source == source {
			paths = append(paths, visit.Path)
		}
	}
	return paths
}

func (a *App) recordRepositoryBrowserVisit(e *cmdexec.Execution, b repositoryBrowser) error {
	const effect = "repository.browse.visited"
	if err := e.Kernel.RequireEffects(effect); err != nil {
		return err
	}
	visit := repositoryBrowserVisit{Source: b.historySource(), Path: b.directory.Path}
	prior := a.prefs.RepositoryBrowserHistory
	if len(prior) > 0 && prior[0] == visit {
		return nil
	}
	history := []repositoryBrowserVisit{visit}
	count := 1
	for _, candidate := range prior {
		if len(history) == 160 {
			break
		}
		if candidate == visit || candidate.Source == visit.Source && count >= 20 {
			continue
		}
		history = append(history, candidate)
		if candidate.Source == visit.Source {
			count++
		}
	}
	stored := a.prefs
	stored.RepositoryBrowserHistory = history
	if err := a.persistPrefs(stored); err != nil {
		return err
	}
	return e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{{Kind: effect, After: b.target()}}, func() cmdkernel.StateToken {
		a.prefs.RepositoryBrowserHistory = history
		return a.uiStateToken()
	})
}

func (a *App) publishRepositoryBrowser(e *cmdexec.Execution, kind string, next repositoryBrowser) error {
	if !e.Kernel.CheckContext() {
		return fmt.Errorf("仓库浏览窗口已变化")
	}
	effect := cmdkernel.Effect{Kind: kind, Before: a.repoBrowser.target(), After: next.target()}
	return e.Kernel.CommitGuard(cmdkernel.Guard{}, cmdkernel.Guard{}, []cmdkernel.Effect{effect}, func() cmdkernel.StateToken {
		a.repoBrowser = next
		return a.uiStateToken()
	})
}

type repositoryBrowseRequest struct {
	Mode            string `json:"mode"`
	Repository      string `json:"repository,omitempty"`
	Target          string `json:"target,omitempty"`
	Path            string `json:"path,omitempty"`
	Value           string `json:"value,omitempty"`
	Enabled         *bool  `json:"enabled,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

func (a *App) resolveRepositoryBrowse(_ string, args repositoryBrowseRequest) (*auxiliaryIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	if args.Mode == "catalog" {
		return a.resolveCatalogBrowser(args)
	}
	token := a.repositoryBrowserToken()
	if token == "" || args.ProjectionToken != "" && args.ProjectionToken != token {
		return nil, fmt.Errorf("仓库浏览窗口已变化")
	}
	if args.Mode == "choose" {
		return a.resolveCatalogBrowserSelection()
	}
	before, next := a.repoBrowser, a.repoBrowser
	var list, stop bool
	var directory string
	switch args.Mode {
	case "close":
		next = repositoryBrowser{session: before.session}
		stop = true
	case "source":
		sources := a.repositoryBrowserSources()
		i := slices.IndexFunc(sources, func(s browserSource) bool { return s.id == args.Target })
		if i < 0 {
			return nil, fmt.Errorf("仓库连接已变化")
		}
		if args.Target != before.source || sources[i].cfg != before.cfg {
			next = repositoryBrowser{open: true, session: before.session, source: args.Target, cfg: sources[i].cfg, hidden: before.hidden, order: before.order, catalog: before.catalog}
			list = true
		}
	case "address":
		next.address = args.Value
	case "go", "up", "home", "refresh", "enter", "history":
		list = true
		switch args.Mode {
		case "go":
			directory = args.Path
			if directory == "" {
				directory = before.address
			}
			if !filepath.IsAbs(directory) || strings.ContainsAny(directory, "\x00\r\n") {
				return nil, fmt.Errorf("仓库目录须为绝对路径")
			}
		case "up":
			if before.directory.Path == "" {
				return nil, fmt.Errorf("请先打开目录")
			}
			directory = filepath.Dir(before.directory.Path)
		case "refresh":
			directory = before.directory.Path
		case "history":
			if !slices.Contains(a.repositoryBrowserHistory(before), args.Target) {
				return nil, fmt.Errorf("路径历史已变化")
			}
			directory = args.Target
		case "enter":
			if a.chooseJob.Busy || !before.contains(args.Target) {
				return nil, fmt.Errorf("目录选项已变化")
			}
			directory = filepath.Join(before.directory.Path, args.Target)
		}
	case "filter":
		next.query = args.Value
	case "sort":
		switch args.Target {
		case "name-asc", "name-desc", "modified-asc", "modified-desc":
			next.order = args.Target
		default:
			return nil, fmt.Errorf("未知目录排序方式")
		}
		next.directory.Entries = slices.Clone(next.directory.Entries)
		sortRepositoryBrowserEntries(next.directory.Entries, next.order)
	case "hidden":
		if args.Enabled == nil {
			return nil, fmt.Errorf("请选择是否显示隐藏文件夹")
		}
		next.hidden = *args.Enabled
	case "select":
		if a.chooseJob.Busy || args.Target != "" && !before.contains(args.Target) {
			return nil, fmt.Errorf("目录选项已变化")
		}
		next.selected, next.missingSelection = args.Target, false
	default:
		return nil, fmt.Errorf("未知仓库浏览操作")
	}
	if next.selected != "" && !next.contains(next.selected) {
		next.selected = ""
		next.missingSelection = true
	}
	if args.Mode == "filter" || args.Mode == "hidden" {
		if strings.TrimSpace(next.query) != "" {
			if matches := next.visibleEntries(); len(matches) == 1 {
				next.selected, next.missingSelection = matches[0].Name, false
			}
		} else if args.Mode == "filter" && strings.TrimSpace(before.query) != "" && next.selected == "" {
			// Explicitly clearing the filter returns to the displayed directory.
			next.missingSelection = false
		}
	}
	intent := &auxiliaryIntent{before: before.target(), after: next.target(), kind: "repository.browse.changed", changed: true}
	intent.validate = func() error {
		if token != a.repositoryBrowserToken() {
			return fmt.Errorf("仓库浏览窗口已变化")
		}
		return nil
	}
	intent.swap = func() {
		a.repoBrowser = next
		if args.Mode == "address" && next.address != before.address && !a.chooseJob.Busy {
			a.chooseJob.Err = ""
		}
	}
	if stop {
		intent.afterApply = func() { a.chooseJob.Stop() }
	}
	if list {
		intent.afterApply = func() { a.loadRepositoryBrowser(a.commands.active, directory) }
	}
	return intent, nil
}

func (a *App) repositoryBrowserSelection() (string, bool) {
	b := a.repoBrowser
	if !b.open || a.chooseJob.Busy || b.directory.Path == "" || b.address != b.directory.Path || b.selected == ".." || b.missingSelection || (b.selected == "" && strings.TrimSpace(b.query) != "") {
		return "", false
	}
	directory := b.directory.Path
	if b.selected != "" {
		directory = filepath.Join(directory, b.selected)
	}
	return directory, true
}

func (a *App) repositoryBrowserOpenRequest() (string, cmdexec.Args, bool) {
	b := a.repoBrowser
	directory, ok := a.repositoryBrowserSelection()
	if !ok || b.catalog != nil {
		return "", cmdexec.Args{}, false
	}
	args := cmdexec.Args{Path: directory, ProjectionToken: a.repositoryBrowserToken()}
	if b.cfg.Host == "" {
		return "repo.open", args, true
	}
	args.Host, args.User, args.Adapter, args.Git, args.Python = b.cfg.Host, b.cfg.User, b.cfg.Adapter, b.cfg.Git, b.cfg.Python
	if b.cfg.Port > 0 {
		args.Port = strconv.Itoa(b.cfg.Port)
	}
	return "repo.ssh.open", args, true
}

func (a *App) validateRepositoryBrowserOpen(id string, args cmdexec.Args) error {
	command, expected, ready := a.repositoryBrowserOpenRequest()
	if !ready || command != id || expected.ProjectionToken != args.ProjectionToken || expected.Path != args.Path ||
		expected.Host != args.Host || expected.User != args.User || expected.Port != args.Port || expected.Adapter != args.Adapter || expected.Git != args.Git || expected.Python != args.Python {
		return fmt.Errorf("仓库浏览窗口已变化")
	}
	return nil
}

func (a *App) finishRepositoryBrowserSelection(e *cmdexec.Execution, id string, args cmdexec.Args) error {
	if args.ProjectionToken == "" {
		return nil
	}
	if err := a.validateRepositoryBrowserOpen(id, args); err != nil {
		return err
	}
	return a.publishRepositoryBrowser(e, "panel.closed", repositoryBrowser{session: a.repoBrowser.session})
}
