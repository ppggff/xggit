package repocatalog

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"xggit/internal/address"
)

// Namespaced references keep v2 catalogs readable by older builds. Never use
// display names or CLI aliases as collaboration or workspace identities.
const cliPrefix = "xggit://"

func (c Catalog) CLINames() map[string]string {
	names := map[string]string{}
	for k, r := range c.Aliases {
		if n, ok := strings.CutPrefix(k, cliPrefix); ok && address.Alias(n) && (names[r.EntryID] == "" || n < names[r.EntryID]) {
			names[r.EntryID] = n
		}
	}
	return names
}
func slug(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_':
			b.WriteRune(r)
		default:
			b.WriteByte('-')
		}
		if b.Len() >= 50 {
			break
		}
	}
	return strings.Trim(b.String(), "-_")
}
func (c *Catalog) ensureCLINames() {
	names := c.CLINames()
	var ids []string
	for id := range c.Entries {
		if names[id] == "" {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	for _, id := range ids {
		e := c.Entries[id]
		s := e.Sources[e.DefaultSourceID]
		var base string
		if s.Local != nil {
			base = slug(path.Base(s.Local.Path))
		} else if s.SSH != nil {
			p := c.Connections[s.SSH.ConnectionID]
			remote := slug(p.Name)
			if remote == "" {
				remote = slug(p.Host)
			}
			base = slug(path.Base(s.SSH.Path) + "-" + remote)
		}
		if base == "" {
			base = "repo"
		}
		name := base
		for n := 2; !address.Alias(name) || c.Aliases[cliPrefix+name].EntryID != ""; n++ {
			name = fmt.Sprintf("%s-%d", base, n)
		}
		c.Aliases[cliPrefix+name] = Reference{id, e.DefaultSourceID}
	}
}
func (c *Catalog) SetCLIAlias(id, name string) error {
	e, ok := c.Entries[id]
	if !ok || !address.Alias(name) {
		return fmt.Errorf("invalid or reserved repository alias")
	}
	if old, ok := c.Aliases[cliPrefix+name]; ok && old.EntryID != id {
		return fmt.Errorf("repository alias already in use")
	}
	for k, r := range c.Aliases {
		if r.EntryID == id && strings.HasPrefix(k, cliPrefix) {
			delete(c.Aliases, k)
		}
	}
	c.Aliases[cliPrefix+name] = Reference{id, e.DefaultSourceID}
	return nil
}
