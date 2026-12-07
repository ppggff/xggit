package repocatalog

import "fmt"

// RegisterObserved records one actually observed source with explicit profile
// choices. It reuses identity/alias calculation, never ImportLegacy's implicit
// application-wide default/profile reconciliation. The caller owns persistence.
func (c *Catalog) RegisterObserved(source Source, locations []string) (Reference, error) {
	if err := c.Validate(); err != nil {
		return Reference{}, err
	}
	if !source.TargetObserved || source.CanonicalIdentity == "" || len(locations) == 0 {
		return Reference{}, fmt.Errorf("来源目标尚未验证")
	}
	execution, ok := c.Executions[source.ExecutionID]
	if !ok || execution.Backend != source.Kind {
		return Reference{}, fmt.Errorf("执行配置不适用于此来源")
	}
	repo := LegacyRepository{Identity: source.CanonicalIdentity, Observed: true}
	switch source.Kind {
	case LocalGit:
		if source.Local == nil || source.SSH != nil {
			return Reference{}, fmt.Errorf("无效本地来源")
		}
		repo.Path = source.Local.Path
	case SSHGit:
		if source.SSH == nil || source.Local != nil {
			return Reference{}, fmt.Errorf("无效远端来源")
		}
		connection, ok := c.Connections[source.SSH.ConnectionID]
		if !ok {
			return Reference{}, fmt.Errorf("连接配置不存在")
		}
		repo.Path = source.SSH.Path
		repo.Endpoint = connection.Endpoint()
	default:
		return Reference{}, fmt.Errorf("无效仓库来源类型")
	}
	next := c.Clone()
	for _, location := range locations {
		repo.Location = location
		if err := next.recordSourceObservation(repo, source); err != nil {
			return Reference{}, err
		}
	}
	ref, ok := next.Resolve(source.CanonicalIdentity)
	if !ok {
		return Reference{}, fmt.Errorf("仓库身份未登记")
	}
	entry := next.Entries[ref.EntryID]
	installed := entry.Sources[ref.SourceID]
	installed.ExecutionID = source.ExecutionID
	if source.SSH != nil {
		owned := *installed.SSH
		owned.ConnectionID = source.SSH.ConnectionID
		installed.SSH = &owned
	}
	entry.Sources[ref.SourceID] = installed
	next.Entries[entry.ID] = entry
	if err := next.Validate(); err != nil {
		return Reference{}, err
	}
	*c = next
	return ref, nil
}
