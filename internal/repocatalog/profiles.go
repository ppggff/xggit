package repocatalog

import (
	"crypto/rand"
	"fmt"
	"slices"
)

// Named profiles have stable IDs; their content is captured by runtime Bindings.
func NewProfileID(kind string) string { return fmt.Sprintf("%s-user-%x", kind, rand.Text()) }
func (c Catalog) ConnectionRefs(id string) []Reference {
	var refs []Reference
	for _, e := range c.Entries {
		for _, s := range e.Sources {
			if s.SSH != nil && s.SSH.ConnectionID == id {
				refs = append(refs, Reference{e.ID, s.ID})
			}
		}
	}
	slices.SortFunc(refs, func(a, b Reference) int {
		if a.EntryID+a.SourceID < b.EntryID+b.SourceID {
			return -1
		}
		if a == b {
			return 0
		}
		return 1
	})
	return refs
}
func (c Catalog) ExecutionRefs(id string) []Reference {
	var refs []Reference
	for _, e := range c.Entries {
		for _, s := range e.Sources {
			if s.ExecutionID == id {
				refs = append(refs, Reference{e.ID, s.ID})
			}
		}
	}
	slices.SortFunc(refs, func(a, b Reference) int {
		if a.EntryID+a.SourceID < b.EntryID+b.SourceID {
			return -1
		}
		if a == b {
			return 0
		}
		return 1
	})
	return refs
}
func (c Catalog) ReservedConnection(id string) bool {
	p, ok := c.Connections[id]
	if !ok {
		return false
	}
	legacy, _ := LegacyConnectionIDs(p.Endpoint())
	return id == legacy
}
func (c Catalog) ReservedExecution(id string) bool {
	if id == LocalDefaultExecution {
		return true
	}
	for _, p := range c.Connections {
		_, legacy := LegacyConnectionIDs(p.Endpoint())
		if id == legacy {
			return true
		}
	}
	return false
}
func (c *Catalog) PutConnection(p ConnectionProfile) error {
	if p.ID == "" {
		return fmt.Errorf("连接配置 ID 不能为空")
	}
	if old, ok := c.Connections[p.ID]; ok && old.Endpoint() != p.Endpoint() && (len(c.ConnectionRefs(p.ID)) > 0 || c.ReservedConnection(p.ID)) {
		return fmt.Errorf("使用中的连接目标不可直接修改，请新建连接并切换仓库来源")
	}
	next := c.Clone()
	next.Connections[p.ID] = p
	next.Managed = true
	if err := next.Validate(); err != nil {
		return err
	}
	*c = next
	return nil
}
func (c *Catalog) PutExecution(p ExecutionProfile) error {
	if p.ID == LocalDefaultExecution {
		return fmt.Errorf("应用默认 Git 请在设置中修改")
	}
	if old, ok := c.Executions[p.ID]; ok && old.Backend != p.Backend && len(c.ExecutionRefs(p.ID)) > 0 {
		return fmt.Errorf("使用中的执行配置不能更改后端类型")
	}
	next := c.Clone()
	next.Executions[p.ID] = p
	next.Managed = true
	if err := next.Validate(); err != nil {
		return err
	}
	*c = next
	return nil
}
func (c *Catalog) RemoveConnection(id string) error {
	if _, ok := c.Connections[id]; !ok {
		return fmt.Errorf("连接配置不存在")
	}
	if len(c.ConnectionRefs(id)) > 0 {
		return fmt.Errorf("连接配置仍被来源引用")
	}
	if c.ReservedConnection(id) {
		return fmt.Errorf("兼容默认配置不可删除")
	}
	delete(c.Connections, id)
	return nil
}
func (c *Catalog) RemoveExecution(id string) error {
	if _, ok := c.Executions[id]; !ok {
		return fmt.Errorf("执行配置不存在")
	}
	if len(c.ExecutionRefs(id)) > 0 {
		return fmt.Errorf("执行配置仍被来源引用")
	}
	if c.ReservedExecution(id) {
		return fmt.Errorf("兼容默认配置不可删除")
	}
	delete(c.Executions, id)
	return nil
}

// BindSource retains the old source and its aliases. Only explicitly validated
// locators in this entry may be rebound; another managed entry is never merged.
func (c *Catalog) BindSource(key string, s Source, locators []string) (Reference, error) {
	next := c.Clone()
	ref, err := next.bindSource(key, s, locators)
	if err == nil {
		*c = next
	}
	return ref, err
}
func (c *Catalog) bindSource(key string, s Source, locators []string) (Reference, error) {
	s = cloneSource(s)
	_, e, _, err := c.Lookup(key)
	if err != nil {
		return Reference{}, err
	}
	if !s.TargetObserved || s.CanonicalIdentity == "" {
		return Reference{}, fmt.Errorf("来源目标尚未验证")
	}
	id := stableID("source", s.CanonicalIdentity)
	if r, ok := c.Resolve(s.CanonicalIdentity); ok {
		if r.EntryID != e.ID {
			return Reference{}, fmt.Errorf("目标已由其他仓库条目管理")
		}
		id = r.SourceID
	}
	s.ID = id
	ref := Reference{e.ID, id}
	for _, key := range append(slices.Clone(locators), s.CanonicalIdentity) {
		if prior, ok := c.Resolve(key); ok && prior.EntryID != e.ID {
			return ref, fmt.Errorf("目标已由其他仓库条目管理")
		}
	}
	if old, ok := e.Sources[id]; ok {
		for _, location := range old.WorktreeLocations {
			if !slices.Contains(s.WorktreeLocations, location) {
				s.WorktreeLocations = append(s.WorktreeLocations, location)
			}
		}
	}
	slices.Sort(s.WorktreeLocations)
	s.WorktreeLocations = slices.Compact(s.WorktreeLocations)
	e.Sources[id] = s
	e.DefaultSourceID = id
	e.Managed = true
	c.Entries[e.ID] = e
	for _, key := range append(slices.Clone(locators), s.CanonicalIdentity) {
		c.Aliases[key] = ref
	}
	if _, ok := c.Aliases[e.ID]; ok {
		c.Aliases[e.ID] = ref
	}
	return ref, c.Validate()
}

// InternExecution never replaces a mutable shared profile whose original hash
// now names different content. Implicit per-repository choices are value copies.
func (c *Catalog) InternExecution(p ExecutionProfile) string {
	id := ExecutionID(p)
	if old, ok := c.Executions[id]; ok {
		if ExecutionID(old) == ExecutionID(p) {
			return id
		}
		id = NewProfileID("execution")
	}
	p.ID = id
	c.Executions[id] = p
	return id
}

// SetApplicationGit updates only the application-owned default. Explicit
// repository profiles and their source/connection bindings remain independent.
func (c *Catalog) SetApplicationGit(git string) error {
	next := c.Clone()
	p, ok := next.Executions[LocalDefaultExecution]
	if !ok {
		p = ExecutionProfile{ID: LocalDefaultExecution, Name: "Local Git", Backend: LocalGit, Adapter: "local"}
	}
	p.Git = git
	next.Executions[LocalDefaultExecution] = p
	if err := next.Validate(); err != nil {
		return err
	}
	*c = next
	return nil
}
