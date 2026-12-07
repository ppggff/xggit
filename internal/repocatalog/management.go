package repocatalog

import (
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
)

func (p ConnectionProfile) Endpoint() string {
	host := p.Host
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if p.Port > 0 {
		host += ":" + strconv.Itoa(p.Port)
	}
	u := url.URL{Scheme: "ssh", Host: host, Path: "/"}
	if p.User != "" {
		u.User = url.User(p.User)
	}
	return u.String()
}
func ExecutionID(p ExecutionProfile) string {
	p.ID, p.Name = "", ""
	data, _ := json.Marshal(p)
	return stableID("execution", string(data))
}
func (c Catalog) Lookup(key string) (Reference, Entry, Source, error) {
	r, ok := c.Resolve(key)
	if !ok {
		return Reference{}, Entry{}, Source{}, errors.New("仓库条目不存在")
	}
	e, ok := c.Entries[r.EntryID]
	if !ok {
		return Reference{}, Entry{}, Source{}, errors.New("仓库条目不存在")
	}
	s, ok := e.Sources[r.SourceID]
	if !ok {
		return Reference{}, Entry{}, Source{}, errors.New("仓库来源不存在")
	}
	return r, e, s, nil
}

// Manage marks explicit user intent; legacy reconciliation must not rename,
// merge away, or replace the selected execution profile of this entry.
func (c *Catalog) Manage(key string, name, group *string, favorite *bool, execution string, archived *bool) (Reference, error) {
	r, e, s, err := c.Lookup(key)
	if err != nil {
		return Reference{}, err
	}
	if name != nil {
		if !validText(*name) {
			return r, errors.New("无效仓库名称")
		}
		e.Name = *name
	}
	if group != nil {
		if !validText(*group) {
			return r, errors.New("无效仓库分组")
		}
		e.Group = *group
	}
	if favorite != nil {
		e.Favorite = *favorite
	}
	if archived != nil {
		e.Archived = *archived
	}
	if execution != "" {
		p, ok := c.Executions[execution]
		if !ok || p.Backend != s.Kind {
			return r, errors.New("执行配置不适用于此来源")
		}
		s.ExecutionID = execution
		e.Sources[s.ID] = s
	}
	e.Managed = true
	c.Entries[e.ID] = e
	return r, nil
}
