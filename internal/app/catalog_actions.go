package app

import (
	"fmt"
	"strings"
	"time"

	"xggit/internal/cmdexec"
	"xggit/internal/connectionform"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func (a *App) catalogUpdate(edit func(*repocatalog.Catalog) error) error {
	if a.catalog.store == nil {
		return fmt.Errorf("仓库目录不可用")
	}
	c := a.catalog.store.Snapshot()
	if err := a.catalog.store.Update(c.Revision, nil, edit); err != nil {
		return err
	}
	a.syncCatalogNames()
	return nil
}
func catalogArgumentText(args cmdexec.Args, name string) string {
	switch name {
	case "connection":
		return args.Connection
	case "execution":
		return args.Execution
	case "name":
		return args.Name
	case "group":
		return args.Group
	case "path":
		return args.Path
	case "kind":
		return args.Kind
	case "host":
		return args.Host
	case "user":
		return args.User
	case "port":
		return args.Port
	case "git":
		return args.Git
	case "adapter":
		return args.Adapter
	case "python":
		return args.Python
	}
	return ""
}
func (a *App) catalogCandidate(d catalogDraft) (string, gitread.Executor, error) {
	var err error
	d, err = a.resolveCatalogProfiles(d)
	if err != nil {
		return "", gitread.Executor{}, err
	}
	if d.Kind == "local-git" {
		if strings.TrimSpace(d.Path) == "" {
			return "", gitread.Executor{}, fmt.Errorf("请输入仓库路径")
		}
		e := a.gitExecutor()
		if d.Git != "" {
			value, err := gitread.NormalizeExecutable(d.Git)
			if err != nil {
				return "", e, err
			}
			e = gitread.Executor{Executable: value}
		}
		return d.Path, e, nil
	}
	if d.Kind != "ssh-git" {
		return "", gitread.Executor{}, fmt.Errorf("无效仓库来源类型")
	}
	cfg, location, err := connectionform.Address{Host: d.Host, User: d.User, Port: d.Port, Path: d.Path, Git: d.Git, Python: d.Python, Adapter: d.Adapter}.Resolve()
	if err != nil {
		return "", gitread.Executor{}, err
	}
	if location == "" {
		return "", gitread.Executor{}, fmt.Errorf("请输入远程仓库路径")
	}
	return location, gitread.Executor{SSH: cfg}, nil
}
func (a *App) rememberCatalogSession(s *session) {
	if a.catalog.store == nil {
		return
	}
	a.captureSessions()
	if a.catalog.readings == nil {
		a.catalog.readings = map[string]savedSession{}
	}
	for _, saved := range a.prefs.OpenSessions {
		if saved.Path == s.repo.Location() && saved.SourceID != "" {
			a.catalog.readings[catalogSessionKey(repocatalog.Reference{EntryID: saved.EntryID, SourceID: saved.SourceID})] = saved
			return
		}
	}
}
func (a *App) catalogReading(ref repocatalog.Reference) (savedSession, bool) {
	if saved, ok := a.catalog.readings[catalogSessionKey(ref)]; ok {
		return saved, true
	}
	c := a.catalog.store.Snapshot()
	for _, saved := range a.catalog.readings {
		if current, ok := c.Resolve(saved.SourceID); ok && current == ref {
			return saved, true
		}
	}
	return savedSession{}, false
}
func (a *App) touchCatalog(location string) {
	if a.catalog.store == nil {
		return
	}
	_ = a.catalogUpdate(func(c *repocatalog.Catalog) error {
		if ref, ok := c.Resolve(location); ok {
			e := c.Entries[ref.EntryID]
			e.LastOpened = time.Now().UnixMilli()
			c.Entries[e.ID] = e
		}
		return nil
	})
}
