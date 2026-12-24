package app

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/connectionform"
	"xggit/internal/repocatalog"
)

// The chooser is transient. Only its originating catalog editor may accept a
// result, and acceptance uses the same draft plan as manual catalog edits.
type catalogBrowserTarget struct {
	store      *repocatalog.Store
	panelToken string
	draftToken string
	key        string
	custom     browserSource
}

func (a *App) catalogBrowserAvailable() bool {
	section := a.catalog.panel.Section
	return a.catalog.panel.Open && (section == "" || section == "repositories") && a.catalogPanelDisabled("catalog.select") == ""
}

func (a *App) catalogBrowserCurrent(target *catalogBrowserTarget) bool {
	if target == nil || !a.catalogBrowserAvailable() || a.catalog.store != target.store || a.catalogPanelToken() != target.panelToken {
		return false
	}
	key, _ := a.catalogDraftValue(a.catalog.panel.Selected)
	return key == target.key && a.draftFormState("catalog", key).Token == target.draftToken
}

func (a *App) resolveCatalogBrowser(args repositoryBrowseRequest) (*auxiliaryIntent, error) {
	if a.repoBrowser.open || a.chooseJob.Busy || a.exportJob.Busy || !a.catalogBrowserAvailable() {
		return nil, fmt.Errorf("仓库配置当前不可编辑")
	}
	key, d := a.catalogDraftValue(a.catalog.panel.Selected)
	requested := key
	if args.Repository != "" {
		requested, _ = a.catalogDraftValue(args.Repository)
	}
	if requested != key || args.ProjectionToken != "" && args.ProjectionToken != a.catalogPanelToken() {
		return nil, fmt.Errorf("仓库草稿已变化，请重新浏览")
	}
	target := &catalogBrowserTarget{store: a.catalog.store, key: key, panelToken: a.catalogPanelToken(), draftToken: a.draftFormState("catalog", key).Token}
	next := repositoryBrowser{open: true, session: a.repoBrowser.session + 1, source: "local", catalog: target}
	if d.Kind == "ssh-git" {
		if d.Connection != "" {
			for _, source := range a.repositoryBrowserSources() {
				if source.id == "saved:"+d.Connection {
					next.source, next.cfg = source.id, source.cfg
					break
				}
			}
		} else if cfg, _, err := (connectionform.Address{Host: d.Host, User: d.User, Port: d.Port, Adapter: d.Adapter, Git: d.Git, Python: d.Python}).Resolve(); err == nil {
			target.custom = browserSource{id: "catalog-draft", label: a.tr("自定义连接") + " · " + strings.TrimSuffix(cfg.ID(), "/"), cfg: cfg}
			next.source, next.cfg = target.custom.id, cfg
		}
	}
	start := ""
	if (next.cfg.Host != "") == (d.Kind == "ssh-git") && filepath.IsAbs(d.Path) {
		start = d.Path
	}
	return &auxiliaryIntent{
		before: a.repoBrowser.target(), after: next.target(), kind: "repository.browse.opened", changed: true,
		validate: func() error {
			if !a.catalogBrowserCurrent(target) || a.repoBrowser.open {
				return fmt.Errorf("仓库草稿已变化，请重新浏览")
			}
			return nil
		},
		swap:       func() { a.repoBrowser = next },
		afterApply: func() { a.loadRepositoryBrowser(a.commands.active, start) },
	}, nil
}

func (a *App) resolveCatalogBrowserSelection() (*auxiliaryIntent, error) {
	b := a.repoBrowser
	if !a.catalogBrowserCurrent(b.catalog) {
		return nil, fmt.Errorf("仓库草稿已变化，请重新浏览")
	}
	directory, ready := a.repositoryBrowserSelection()
	if !ready {
		return nil, fmt.Errorf("请先打开目录")
	}
	args := cmdexec.Args{Repository: b.catalog.key, ProjectionToken: b.catalog.draftToken, Path: directory, Kind: "local-git",
		Present: map[string]bool{"kind": true, "path": true, "host": true, "user": true, "port": true, "connection": true}}
	if b.cfg.Host != "" {
		args.Kind, args.Host, args.User = "ssh-git", b.cfg.Host, b.cfg.User
		if b.cfg.Port != 0 {
			args.Port = strconv.Itoa(b.cfg.Port)
		}
		if connection, saved := strings.CutPrefix(b.source, "saved:"); saved {
			args.Connection = connection
		}
	}
	_, before := a.catalogDraftValue(b.catalog.key)
	if args.Kind != before.Kind {
		args.Present["git"], args.Present["python"] = true, true
		args.Git, args.Python = b.cfg.Git, b.cfg.Python
	}
	intent, err := a.resolveCatalogDraft(args)
	if err != nil {
		return nil, err
	}
	intent.afterApply = func() {
		e := a.commands.active
		if err := a.publishRepositoryBrowser(e, "panel.closed", repositoryBrowser{session: b.session}); err != nil {
			e.Fail("repository_browser_publication", err.Error())
		}
	}
	return intent, nil
}
