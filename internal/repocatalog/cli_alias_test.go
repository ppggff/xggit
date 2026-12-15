package repocatalog

import "testing"

func TestSavedCLIAliases(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { s.Close() }()
	if err = s.Update(0, nil, func(c *Catalog) error { return c.ImportLegacy(legacyFixture()) }); err != nil {
		t.Fatal(err)
	}
	c := s.Snapshot()
	local, _ := c.Resolve("/repo")
	remote, _ := c.Resolve("ssh://host/repo")
	if c.CLINames()[local.EntryID] != "repo" || c.CLINames()[remote.EntryID] != "repo-host" {
		t.Fatal(c.CLINames())
	}
	if err = s.Update(c.Revision, nil, func(c *Catalog) error {
		in := LegacySnapshot{Repositories: []LegacyRepository{{Location: "/else/repo", Path: "/else/repo"}}}
		return c.ImportLegacy(in)
	}); err != nil {
		t.Fatal(err)
	}
	c = s.Snapshot()
	other, _ := c.Resolve("/else/repo")
	if c.CLINames()[other.EntryID] != "repo-2" {
		t.Fatal(c.CLINames())
	}
	for _, bad := range []string{"repo-2", "git", "ui", "app", "collab", "A/b", "work dir", ""} {
		if err = c.SetCLIAlias(local.EntryID, bad); err == nil || c.CLINames()[local.EntryID] != "repo" {
			t.Fatal(bad)
		}
	}
	if err = s.Update(c.Revision, nil, func(c *Catalog) error { return c.SetCLIAlias(local.EntryID, "mine") }); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	c = s.Snapshot()
	if c.CLINames()[local.EntryID] != "mine" || c.CLINames()[other.EntryID] != "repo-2" {
		t.Fatal(c.CLINames())
	}
}
