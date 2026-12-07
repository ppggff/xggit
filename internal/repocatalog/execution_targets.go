package repocatalog

import (
	"fmt"
	"slices"
)

// ExecutionProbeTarget is detached configuration data. The execution layer
// acquires a Binding and performs each required verification in this order.
type ExecutionProbeTarget struct {
	ConnectionID, Host, User, Git, Python, Adapter string
	Port                                           int
}

func (c Catalog) ExecutionProbeTargets(p ExecutionProfile, connection string) ([]ExecutionProbeTarget, error) {
	if p.Backend == LocalGit {
		return []ExecutionProbeTarget{{Git: p.Git, Adapter: "local"}}, nil
	}
	if p.Backend != SSHGit {
		return nil, fmt.Errorf("不支持的执行后端")
	}
	var ids []string
	for _, ref := range c.ExecutionRefs(p.ID) {
		s := c.Entries[ref.EntryID].Sources[ref.SourceID]
		if s.SSH == nil {
			return nil, fmt.Errorf("远端执行配置引用了非 SSH 来源")
		}
		if !slices.Contains(ids, s.SSH.ConnectionID) {
			ids = append(ids, s.SSH.ConnectionID)
		}
	}
	if connection != "" && !slices.Contains(ids, connection) {
		ids = append(ids, connection)
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("远端执行配置需要选择验证连接")
	}
	out := make([]ExecutionProbeTarget, 0, len(ids))
	for _, id := range ids {
		conn, ok := c.Connections[id]
		if !ok {
			return nil, fmt.Errorf("连接配置不存在")
		}
		out = append(out, ExecutionProbeTarget{ConnectionID: id, Host: conn.Host, User: conn.User, Port: conn.Port, Git: p.Git, Python: p.Python, Adapter: p.Adapter})
	}
	return out, nil
}
