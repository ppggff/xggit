package app

import (
	"fmt"
	"sort"
	"strconv"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func profileTarget(target string) string {
	if target == "" {
		return "new"
	}
	return target
}

func connectionTargetChanged(c repocatalog.Catalog, p repocatalog.ConnectionProfile) bool {
	old, ok := c.Connections[p.ID]
	return !ok || old.Endpoint() != p.Endpoint()
}

type profileDraft struct{ Name, Backend, Host, User, Port, Git, Python, Adapter, Connection string }
type profileCheck struct{ Kind, Target, Version string }

func profileKey(kind, target string) string { return kind + "/" + target }
func (a *App) profileDraftFor(kind, target string) *profileDraft {
	if target == "" {
		target = "new"
	}
	p := &a.catalog.panel
	if p.ProfileDrafts == nil {
		p.ProfileDrafts = map[string]*profileDraft{}
	}
	key := profileKey(kind, target)
	if d := p.ProfileDrafts[key]; d != nil {
		return d
	}
	d := a.initialProfileDraft(kind, target)
	p.ProfileDrafts[key] = &d
	return &d
}
func (a *App) initialProfileDraft(kind, target string) profileDraft {
	d := profileDraft{Backend: "local-git", Python: "python3", Adapter: "ssh-native"}
	if a.catalog.store != nil {
		c := a.catalog.store.Snapshot()
		if kind == "connection" {
			if v, ok := c.Connections[target]; ok {
				d.Name, d.Host, d.User = v.Name, v.Host, v.User
				if v.Port > 0 {
					d.Port = strconv.Itoa(v.Port)
				}
			}
		} else if v, ok := c.Executions[target]; ok {
			d.Name, d.Backend, d.Git, d.Python, d.Adapter = v.Name, string(v.Backend), v.Git, v.Python, v.Adapter
		}
	}
	return d
}
func sortedProfileIDs[T any](values map[string]T) []string {
	ids := make([]string, 0, len(values))
	for id := range values {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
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
func (a *App) connectionCandidate(args cmdexec.Args) (repocatalog.ConnectionProfile, error) {
	var p repocatalog.ConnectionProfile
	if args.Target != "" && args.Target != "new" {
		var ok bool
		p, ok = a.catalog.store.Snapshot().Connections[args.Target]
		if !ok {
			return p, fmt.Errorf("连接配置不存在")
		}
	}
	if args.Present["name"] {
		p.Name = args.Name
	}
	if args.Present["host"] {
		p.Host = args.Host
	}
	if args.Present["user"] {
		p.User = args.User
	}
	if args.Present["port"] {
		p.Port = 0
		if args.Port != "" {
			n, e := strconv.Atoi(args.Port)
			if e != nil {
				return p, fmt.Errorf("SSH 端口无效")
			}
			p.Port = n
		}
	}
	cfg := gitread.SSHConfig{Host: p.Host, User: p.User, Port: p.Port}
	return p, cfg.Validate()
}
func (a *App) executionCandidate(args cmdexec.Args) (repocatalog.ExecutionProfile, error) {
	p := repocatalog.ExecutionProfile{Backend: repocatalog.LocalGit, Adapter: "local"}
	if args.Target != "" && args.Target != "new" {
		var ok bool
		p, ok = a.catalog.store.Snapshot().Executions[args.Target]
		if !ok {
			return p, fmt.Errorf("执行配置不存在")
		}
	}
	if args.Present["name"] {
		p.Name = args.Name
	}
	if args.Kind != "" {
		p.Backend = repocatalog.Kind(args.Kind)
	}
	if args.Present["git"] {
		p.Git = args.Git
	}
	if args.Present["python"] {
		p.Python = args.Python
	}
	if p.Backend == repocatalog.LocalGit {
		if args.Present["adapter"] && args.Adapter != "" && args.Adapter != "local" {
			return p, fmt.Errorf("本地执行配置不接受 SSH 策略")
		}
		p.Adapter, p.Python = "local", ""
		v, e := gitread.NormalizeExecutable(p.Git)
		p.Git = v
		return p, e
	}
	if p.Backend != repocatalog.SSHGit {
		return p, fmt.Errorf("不支持的执行后端")
	}
	if args.Present["adapter"] {
		p.Adapter = args.Adapter
	}
	if p.Adapter == "" || p.Adapter == "local" {
		p.Adapter = "ssh-helper"
	}
	if p.Adapter == "ssh-native" {
		p.Python = ""
	}
	if p.Python == "" {
		if p.Adapter == "ssh-helper" {
			p.Python = "python3"
		}
	}
	return p, (gitread.SSHConfig{Host: "validation-host", Git: p.Git, Python: p.Python, Adapter: p.Adapter}).Validate()
}
