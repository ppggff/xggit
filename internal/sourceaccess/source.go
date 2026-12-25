// Package sourceaccess tells how the source of a repository in the catalog is
// reached: where it is, and what runs Git there.
package sourceaccess

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

// Location names a source as the rest of the application does.
func Location(c repocatalog.Catalog, s repocatalog.Source) string {
	if s.Local != nil {
		return s.Local.Path
	}
	conn := c.Connections[s.SSH.ConnectionID]
	return gitread.SSHConfig{Host: conn.Host, User: conn.User, Port: conn.Port}.Location(s.SSH.Path)
}

// Executor runs Git for a source. The application's own program is passed in, so
// that work which has begun with one does not go on with another.
func Executor(c repocatalog.Catalog, ref repocatalog.Reference, application gitread.Executor) (gitread.Executor, error) {
	s, ok := c.Entries[ref.EntryID].Sources[ref.SourceID]
	if !ok {
		return gitread.Executor{}, fmt.Errorf("仓库来源不存在")
	}
	p, ok := c.Executions[s.ExecutionID]
	if !ok || p.Backend != s.Kind {
		return gitread.Executor{}, fmt.Errorf("执行配置不适用于此来源")
	}
	if s.Kind == repocatalog.LocalGit {
		if p.ID == repocatalog.LocalDefaultExecution {
			return application, nil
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

// Key changes when reading a source would no longer be the same: with the
// source, its profiles, and which source its entry opens. Names, the order and
// when it was opened do not matter. It is empty for a source that cannot be
// read.
func Key(c repocatalog.Catalog, ref repocatalog.Reference) string {
	entry, ok := c.Entries[ref.EntryID]
	if !ok || entry.Archived {
		return ""
	}
	source, ok := entry.Sources[ref.SourceID]
	if !ok {
		return ""
	}
	execution, ok := c.Executions[source.ExecutionID]
	if !ok {
		return ""
	}
	var connection repocatalog.ConnectionProfile
	if source.SSH != nil {
		connection, ok = c.Connections[source.SSH.ConnectionID]
		if !ok {
			return ""
		}
	}
	raw, _ := json.Marshal(struct {
		Source     repocatalog.Source
		Execution  repocatalog.ExecutionProfile
		Connection repocatalog.ConnectionProfile
		Default    string
	}{source, execution, connection, entry.DefaultSourceID})
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}
