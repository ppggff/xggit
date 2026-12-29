package catalog

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"xggit/internal/connectionform"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

const (
	// NewEntry is the target of a repository that has not been added.
	NewEntry = "new"

	localGit = string(repocatalog.LocalGit)
	sshGit   = string(repocatalog.SSHGit)
)

// Draft is what the user has typed about one source of a repository. It need
// not be valid, and the profiles it names may be gone.
type Draft struct {
	Baseline                                                        string // what identified the source when the draft began
	Connection, Execution                                           string
	Kind, Path, Name, Group, Host, User, Port, Git, Python, Adapter string
	Favorite                                                        bool
}

// newDraft is the draft that a source starts with.
func newDraft(c repocatalog.Catalog, key string) Draft {
	d := Draft{Kind: localGit, Python: "python3", Adapter: "ssh-native"}
	if key != NewEntry {
		if _, e, s, err := c.Lookup(key); err == nil {
			d = savedDraft(c, e, s)
		}
	}
	d.Baseline = d.Source()
	return d
}

func savedDraft(c repocatalog.Catalog, e repocatalog.Entry, s repocatalog.Source) Draft {
	p := c.Executions[s.ExecutionID]
	d := Draft{Execution: s.ExecutionID, Name: e.Name, Group: e.Group, Favorite: e.Favorite, Kind: string(s.Kind), Git: p.Git, Python: p.Python, Adapter: p.Adapter}
	if s.Local != nil {
		d.Path = s.Local.Path
		d.Git = localProgram(p)
		return d
	}
	conn := c.Connections[s.SSH.ConnectionID]
	d.Connection, d.Path, d.Host, d.User, d.Port = s.SSH.ConnectionID, s.SSH.Path, conn.Host, conn.User, portText(conn.Port)
	return d
}

// localProgram is how a form shows the program of a profile for this computer:
// an empty one is that of the application.
func localProgram(p repocatalog.ExecutionProfile) string {
	if p.ID == repocatalog.LocalDefaultExecution {
		return ""
	}
	if p.Git == "" {
		return "git"
	}
	return p.Git
}

func portText(port int) string {
	if port <= 0 {
		return ""
	}
	return strconv.Itoa(port)
}

// Source identifies the source that the draft describes. Fields that a chosen
// profile stands for do not count.
func (d Draft) Source() string {
	if d.Connection != "" {
		d.Host, d.User, d.Port = "", "", ""
	}
	adapter := ""
	if d.Execution != "" {
		d.Git, d.Python = "", ""
	} else if d.Kind == sshGit {
		adapter = (gitread.SSHConfig{Adapter: d.Adapter}).EffectiveAdapter()
	}
	data, _ := json.Marshal([]string{d.Kind, d.Path, d.Connection, d.Host, d.User, d.Port, d.Execution, d.Git, d.Python, adapter})
	return string(data)
}

// begun gives a draft from an older file the source that it began with.
func (d Draft) begun(c repocatalog.Catalog, key string) Draft {
	d.Baseline = completeBaseline(d.Baseline)
	if d.Baseline == "" && key != NewEntry {
		d.Baseline = newDraft(c, key).Source()
	}
	return d
}

// completeBaseline adds the adapter, which older files do not have.
func completeBaseline(value string) string {
	var parts []string
	if json.Unmarshal([]byte(value), &parts) != nil || len(parts) != 9 {
		return value
	}
	adapter := ""
	if parts[0] == sshGit && parts[6] == "" {
		adapter = "ssh-helper"
	}
	data, _ := json.Marshal(append(parts, adapter))
	return string(data)
}

// same reports whether two drafts would save the same.
func (d Draft) same(other Draft) bool {
	d.Baseline, other.Baseline = "", ""
	// A source on this computer has no adapter. A new draft keeps one for when
	// its kind changes, but the form submits "local".
	if d.Kind == localGit && other.Kind == localGit {
		d.Adapter, other.Adapter = "", ""
	}
	return d == other
}

func (d Draft) arguments() map[string]any {
	adapter := d.Adapter
	if d.Kind == localGit {
		adapter = "local"
	}
	return map[string]any{"kind": d.Kind, "path": d.Path, "name": d.Name, "group": d.Group, "favorite": d.Favorite, "host": d.Host, "user": d.User, "port": d.Port, "git": d.Git, "python": d.Python, "adapter": adapter, "connection": d.Connection, "execution": d.Execution}
}

// address is the server that the draft names, with the path and the programs.
func (d Draft) address() connectionform.Address {
	return connectionform.Address{Host: d.Host, User: d.User, Port: d.Port, Path: d.Path, Git: d.Git, Python: d.Python, Adapter: d.Adapter}
}

// Resolved fills in what the chosen profiles stand for.
func (d Draft) Resolved(c repocatalog.Catalog) (Draft, error) {
	if d.Connection != "" {
		p, ok := c.Connections[d.Connection]
		if !ok || d.Kind != sshGit {
			return d, fmt.Errorf("连接配置不适用于此来源")
		}
		d.Host, d.User, d.Port = p.Host, p.User, portText(p.Port)
	}
	if d.Execution != "" {
		p, ok := c.Executions[d.Execution]
		if !ok || string(p.Backend) != d.Kind {
			return d, errExecution
		}
		d.Git, d.Python, d.Adapter = p.Git, p.Python, p.Adapter
		if p.Backend == repocatalog.LocalGit {
			d.Git = localProgram(p)
		}
	}
	return d, nil
}

var errExecution = fmt.Errorf("执行配置不适用于此来源")

// Candidate is where the draft points and what would run Git there. The
// application's program is for drafts that name none.
func (d Draft) Candidate(c repocatalog.Catalog, application gitread.Executor) (string, gitread.Executor, error) {
	d, err := d.Resolved(c)
	if err != nil {
		return "", gitread.Executor{}, err
	}
	if d.Kind == localGit {
		if strings.TrimSpace(d.Path) == "" {
			return "", gitread.Executor{}, fmt.Errorf("请输入仓库路径")
		}
		if d.Git == "" {
			return d.Path, application, nil
		}
		program, err := gitread.NormalizeExecutable(d.Git)
		if err != nil {
			return "", application, err
		}
		return d.Path, gitread.Executor{Executable: program}, nil
	}
	if d.Kind != sshGit {
		return "", gitread.Executor{}, fmt.Errorf("无效仓库来源类型")
	}
	cfg, location, err := d.address().Resolve()
	if err != nil {
		return "", gitread.Executor{}, err
	}
	if location == "" {
		return "", gitread.Executor{}, fmt.Errorf("请输入远程仓库路径")
	}
	return location, gitread.Executor{SSH: cfg}, nil
}

// Profiles are the profiles that a verified draft uses in the catalog. Those
// that it does not name are added, or found among the ones that are there.
func (d Draft) Profiles(c *repocatalog.Catalog, executor gitread.Executor) (execution, connection string, err error) {
	execution, connection = d.Execution, d.Connection
	if d.Kind == sshGit && connection == "" {
		connection, _ = repocatalog.LegacyConnectionIDs(executor.SSH.ID())
		if _, ok := c.Connections[connection]; !ok {
			c.Connections[connection] = repocatalog.ConnectionProfile{ID: connection, Name: executor.SSH.Host, Host: executor.SSH.Host, User: executor.SSH.User, Port: executor.SSH.Port}
		}
	}
	if execution == "" {
		execution = repocatalog.LocalDefaultExecution
		if d.Kind == sshGit || d.Git != "" {
			p := repocatalog.ExecutionProfile{Name: "Git", Backend: repocatalog.LocalGit, Adapter: "local", Git: executor.Executable}
			if d.Kind == sshGit {
				p.Backend, p.Adapter, p.Git, p.Python = repocatalog.SSHGit, executor.SSH.EffectiveAdapter(), executor.SSH.Git, executor.SSH.Python
			}
			execution = c.InternExecution(p)
		}
	}
	if p, ok := c.Executions[execution]; !ok || string(p.Backend) != d.Kind {
		return "", "", errExecution
	}
	return execution, connection, nil
}

// FolderFields preserves custom Git and Python choices when the selected
// folder is still on the same kind of backend.
func (d Draft) FolderFields(path, profile string, server gitread.SSHConfig) Fields {
	kind, connection, port := "local-git", "", ""
	if server.Host != "" {
		kind, connection = "ssh-git", profile
		if server.Port != 0 {
			port = strconv.Itoa(server.Port)
		}
	}
	fields := Fields{Kind: &kind, Path: &path, Host: &server.Host, User: &server.User, Port: &port, Connection: &connection}
	if kind != d.Kind {
		fields.Git, fields.Python = &server.Git, &server.Python
	}

	return fields
}
