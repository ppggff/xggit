// Package connectionform holds what the windows about connections share: the
// address of an SSH server as typed, the draft of a shared profile, and the
// controls that they show in the same way.
package connectionform

import (
	"fmt"
	"path"
	"strconv"
	"strings"

	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// Address is what the user has typed about a repository on an SSH server. It
// need not be valid.
type Address struct {
	Host, User, Port, Path, Git, Python, Adapter string
}

// Resolve checks the address. The location is empty while no path is given.
func (a Address) Resolve() (gitread.SSHConfig, string, error) {
	cfg := gitread.SSHConfig{Host: strings.TrimSpace(a.Host), User: strings.TrimSpace(a.User), Git: strings.TrimSpace(a.Git), Python: strings.TrimSpace(a.Python), Adapter: a.Adapter}
	if cfg.Adapter == "ssh-native" {
		cfg.Python = ""
	}
	if a.Port != "" {
		n, err := strconv.Atoi(a.Port)
		if err != nil || n < 1 || n > 65535 {
			return cfg, "", fmt.Errorf("SSH 端口无效")
		}
		cfg.Port = n
	}
	if err := cfg.Validate(); err != nil {
		return cfg, "", err
	}
	if a.Path == "" {
		return cfg, "", nil
	}
	if !path.IsAbs(a.Path) || strings.ContainsAny(a.Path, "\x00\r\n") {
		return cfg, "", fmt.Errorf("远程仓库须为绝对路径")
	}
	return cfg, cfg.Location(path.Clean(a.Path)), nil
}

// Server is an SSH server and the programs to use there. What a connection to it
// needs while it runs is no part of it, so it can be kept as state.
type Server struct {
	host, user           string
	port                 int
	git, python, adapter string
}

func ServerOf(c gitread.SSHConfig) Server {
	return Server{c.Host, c.User, c.Port, c.Git, c.Python, c.Adapter}
}

func (s Server) Config() gitread.SSHConfig {
	return gitread.SSHConfig{Host: s.host, User: s.user, Port: s.port, Git: s.git, Python: s.python, Adapter: s.adapter}
}

// NewProfile is the target of a profile that has not been saved.
const NewProfile = "new"

// Draft is what the user has typed about a shared profile. A connection and an
// execution profile each use some of the fields.
type Draft struct{ Name, Backend, Host, User, Port, Git, Python, Adapter, Connection string }

// Target names the profile that a command or a draft is about.
func Target(id string) string {
	if id == "" {
		return NewProfile
	}
	return id
}

// Key identifies a profile among those of both kinds.
func Key(kind, target string) string { return kind + "/" + target }

// NewDraft is the draft that a profile starts with.
func NewDraft(c repocatalog.Catalog, kind, target string) Draft {
	d := Draft{Backend: "local-git", Python: "python3", Adapter: "ssh-native"}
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
	return d
}
