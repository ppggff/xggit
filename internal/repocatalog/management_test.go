package repocatalog

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSchemaV1BackupBeforeFirstManagedWrite(t *testing.T) {
	dir := t.TempDir()
	c := New()
	c.Version = 1
	c.Revision = 7
	raw, _ := json.Marshal(c)
	if err := os.WriteFile(filepath.Join(dir, "catalog.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Snapshot().Version != 2 {
		t.Fatal("not migrated")
	}
	if err = s.Update(7, nil, func(c *Catalog) error { c.Managed = true; return nil }); err != nil {
		t.Fatal(err)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "schema-backups", "catalog-v1-*.json"))
	if len(files) != 1 {
		t.Fatal(files)
	}
	got, _ := os.ReadFile(files[0])
	if !bytes.Equal(raw, got) {
		t.Fatal("backup not original bytes")
	}
	before := s.Snapshot()
	if err = s.Update(before.Revision, nil, func(c *Catalog) error { return nil }); err != nil || s.Snapshot().Revision != before.Revision {
		t.Fatal("not idempotent", err)
	}
}
func TestManagedSSHProfileSurvivesLegacyAndEndpointFormatting(t *testing.T) {
	c := New()
	in := legacyFixture()
	if err := c.ImportLegacy(in); err != nil {
		t.Fatal(err)
	}
	c.Managed = true
	ref, _, source, _ := c.Lookup("ssh://host/repo")
	p := ExecutionProfile{Backend: SSHGit, Adapter: "ssh-helper", Git: "/custom/git", Python: "/custom/python"}
	p.ID = ExecutionID(p)
	c.Executions[p.ID] = p
	name := "Remote"
	if _, err := c.Manage(ref.EntryID, &name, nil, nil, p.ID, nil); err != nil {
		t.Fatal(err)
	}
	in.Connections[0].Git = "/legacy/change"
	if err := c.ImportLegacy(in); err != nil {
		t.Fatal(err)
	}
	_, e, s, _ := c.Lookup(ref.EntryID)
	if s.ExecutionID != p.ID || e.Name != "Remote" || c.Executions[p.ID].Git != "/custom/git" {
		t.Fatal("legacy overrode management", source)
	}
	ep := ConnectionProfile{Host: "2001:db8::1", Port: 2222, User: "dev"}.Endpoint()
	if ep != "ssh://dev@[2001:db8::1]:2222/" {
		t.Fatal(ep)
	}
}
