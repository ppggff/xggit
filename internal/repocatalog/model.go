// Package repocatalog owns saved repository entries and access configuration.
// It contains no UI, Git execution, network probes or live connection handles.
package repocatalog

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const Version = 2

type Kind string

const (
	LocalGit Kind = "local-git"
	SSHGit   Kind = "ssh-git"
)

type LocalLocation struct {
	Path string `json:"path"`
}
type SSHLocation struct {
	ConnectionID string `json:"connectionId"`
	Path         string `json:"path"`
}
type Source struct {
	ID                string         `json:"id"`
	Kind              Kind           `json:"kind"`
	Local             *LocalLocation `json:"local,omitempty"`
	SSH               *SSHLocation   `json:"ssh,omitempty"`
	ExecutionID       string         `json:"executionId"`
	CanonicalIdentity string         `json:"canonicalIdentity,omitempty"`
	TargetObserved    bool           `json:"targetObserved"`
	WorktreeLocations []string       `json:"worktreeLocations,omitempty"`
}
type Entry struct {
	Managed         bool              `json:"managed"`
	LastOpened      int64             `json:"lastOpened"`
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Group           string            `json:"group,omitempty"`
	Favorite        bool              `json:"favorite"`
	Archived        bool              `json:"archived"`
	Order           int               `json:"order"`
	DefaultSourceID string            `json:"defaultSourceId"`
	Sources         map[string]Source `json:"sources"`
}

// ConnectionProfile deliberately contains no authentication material. OpenSSH
// aliases and the user's existing authentication continue to be authoritative.
type ConnectionProfile struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Host string `json:"host"`
	User string `json:"user,omitempty"`
	Port int    `json:"port,omitempty"`
}
type ExecutionProfile struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Backend Kind   `json:"backend"`
	Adapter string `json:"adapter"`
	Git     string `json:"git,omitempty"`
	Python  string `json:"python,omitempty"` // legacy helper only
}
type Reference struct {
	EntryID  string `json:"entryId"`
	SourceID string `json:"sourceId"`
}
type Catalog struct {
	Managed        bool                         `json:"managed"`
	Sort           string                       `json:"sort,omitempty"`
	Version        int                          `json:"version"`
	Revision       uint64                       `json:"revision"`
	Entries        map[string]Entry             `json:"entries"`
	Connections    map[string]ConnectionProfile `json:"connections"`
	Executions     map[string]ExecutionProfile  `json:"executions"`
	Aliases        map[string]Reference         `json:"aliases"`
	LegacyImported bool                         `json:"legacyImported"`
}

const LocalDefaultExecution = "execution-local-default"

func New() Catalog {
	return Catalog{Version: Version, Entries: map[string]Entry{}, Connections: map[string]ConnectionProfile{}, Executions: map[string]ExecutionProfile{}, Aliases: map[string]Reference{}}
}

func stableID(prefix, key string) string {
	h := sha256.Sum256([]byte(key))
	return fmt.Sprintf("%s-%x", prefix, h[:16])
}

// Clone is the ownership boundary for callers and Store snapshots.
func (c Catalog) Clone() Catalog {
	c.Entries = maps.Clone(c.Entries)
	for key, e := range c.Entries {
		e.Sources = maps.Clone(e.Sources)
		for id, s := range e.Sources {
			e.Sources[id] = cloneSource(s)
		}
		c.Entries[key] = e
	}
	c.Connections = maps.Clone(c.Connections)
	c.Executions = maps.Clone(c.Executions)
	c.Aliases = maps.Clone(c.Aliases)
	return c
}

func cloneSource(s Source) Source {
	s.WorktreeLocations = slices.Clone(s.WorktreeLocations)
	if s.Local != nil {
		v := *s.Local
		s.Local = &v
	}
	if s.SSH != nil {
		v := *s.SSH
		s.SSH = &v
	}
	return s
}

// Resolve accepts legacy locations/common identities as well as stable IDs.
// Location aliases identify a source; callers retain the original worktree
// location for reading-state lookup rather than replacing it with the default.
func (c Catalog) Resolve(key string) (Reference, bool) {
	if r, ok := c.Aliases[key]; ok {
		return r, true
	}
	if e, ok := c.Entries[key]; ok {
		return Reference{e.ID, e.DefaultSourceID}, true
	}
	for _, e := range c.Entries {
		if _, ok := e.Sources[key]; ok {
			return Reference{e.ID, key}, true
		}
	}
	return Reference{}, false
}

func validText(v string) bool { return len(v) <= 4096 && !strings.ContainsAny(v, "\x00\r\n") }
func validPath(v string, remote bool) bool {
	if v == "" || !validText(v) {
		return false
	}
	if remote {
		return path.IsAbs(v)
	}
	return filepath.IsAbs(v)
}
func validProgram(v, defaultName string, remote bool) bool {
	return validText(v) && (v == "" || v == defaultName || validPath(v, remote))
}

func (c Catalog) Validate() error {
	if c.Version != Version {
		return fmt.Errorf("unsupported catalog version %d", c.Version)
	}
	if c.Entries == nil || c.Connections == nil || c.Executions == nil || c.Aliases == nil {
		return errors.New("catalog maps must be present")
	}
	if c.Sort != "" && c.Sort != "recent" && c.Sort != "name" && c.Sort != "custom" {
		return errors.New("invalid catalog sort")
	}
	for id, p := range c.Connections {
		if id == "" || p.ID != id || !validText(p.Name) || p.Host == "" || len(p.Host) > 255 || strings.HasPrefix(p.Host, "-") || !validText(p.User) || len(p.User) > 256 || p.Port < 0 || p.Port > 65535 {
			return fmt.Errorf("invalid connection profile %q", id)
		}
		for _, r := range p.Host {
			if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._-:", r) {
				return fmt.Errorf("invalid SSH host in %q", id)
			}
		}
	}
	for id, p := range c.Executions {
		remote := p.Backend == SSHGit
		if id == "" || id != p.ID || !validText(p.Name) || (p.Backend != LocalGit && !remote) || !validProgram(p.Git, "git", remote) {
			return fmt.Errorf("invalid execution profile %q", id)
		}
		if p.Backend == LocalGit && (p.Adapter != "local" || p.Python != "") || remote && ((p.Adapter != "ssh-helper" && p.Adapter != "ssh-native") || p.Adapter == "ssh-helper" && !validProgram(p.Python, "python3", true) || p.Adapter == "ssh-native" && !validText(p.Python)) {
			return fmt.Errorf("unsupported execution adapter in %q", id)
		}
	}
	ids := map[string]bool{}
	for id, e := range c.Entries {
		if id == "" || e.ID != id || ids[id] || !validText(e.Name) || !validText(e.Group) || e.DefaultSourceID == "" {
			return fmt.Errorf("invalid catalog entry %q", id)
		}
		ids[id] = true
		if _, ok := e.Sources[e.DefaultSourceID]; !ok {
			return fmt.Errorf("missing default source in %q", id)
		}
		for sid, s := range e.Sources {
			if sid == "" || s.ID != sid || ids[sid] || !validText(s.CanonicalIdentity) || s.TargetObserved && s.CanonicalIdentity == "" {
				return fmt.Errorf("invalid source %q", sid)
			}
			ids[sid] = true
			p, ok := c.Executions[s.ExecutionID]
			if !ok || p.Backend != s.Kind {
				return fmt.Errorf("missing or incompatible execution profile for %q", sid)
			}
			switch s.Kind {
			case LocalGit:
				if s.Local == nil || s.SSH != nil || !validPath(s.Local.Path, false) {
					return fmt.Errorf("invalid local location in %q", sid)
				}
			case SSHGit:
				if s.SSH == nil || s.Local != nil || !validPath(s.SSH.Path, true) {
					return fmt.Errorf("invalid SSH location in %q", sid)
				}
				if _, ok := c.Connections[s.SSH.ConnectionID]; !ok {
					return fmt.Errorf("missing connection for %q", sid)
				}
			default:
				return fmt.Errorf("unsupported provider %q", s.Kind)
			}
			for _, location := range s.WorktreeLocations {
				if location == "" || !validText(location) {
					return fmt.Errorf("invalid worktree location in %q", sid)
				}
			}
		}
	}
	for key, r := range c.Aliases {
		e, ok := c.Entries[r.EntryID]
		if !ok || key == "" || !validText(key) {
			return errors.New("invalid catalog alias")
		}
		if _, ok := e.Sources[r.SourceID]; !ok {
			return errors.New("catalog alias references missing source")
		}
		if ids[key] {
			if entry, ok := c.Entries[key]; ok {
				if r != (Reference{entry.ID, entry.DefaultSourceID}) {
					return errors.New("alias shadows entry identity")
				}
			} else if _, ok := e.Sources[key]; !ok || key != r.SourceID {
				return errors.New("alias shadows source identity")
			}
		}
	}
	return nil
}
