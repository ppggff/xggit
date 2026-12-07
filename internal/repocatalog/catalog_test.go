package repocatalog

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
)

func legacyFixture() LegacySnapshot {
	return LegacySnapshot{GitExecutable: "/opt/git/bin/git", Connections: []LegacyConnection{{Endpoint: "ssh://host/", Profile: ConnectionProfile{Name: "host", Host: "host"}, Git: "/usr/bin/git", Python: "/usr/bin/python3"}}, Repositories: []LegacyRepository{
		{Location: "/repo", Path: "/repo"},
		{Location: "/linked", Path: "/linked"},
		{Location: "/offline", Path: "/offline"},
		{Location: "ssh://host/repo", Path: "/repo", Endpoint: "ssh://host/"},
	}}
}

func TestImportIdentityIsolationIdempotencyAndObservation(t *testing.T) {
	c := New()
	in := legacyFixture()
	if err := c.ImportLegacy(in); err != nil {
		t.Fatal(err)
	}
	before := c.Clone()
	if err := c.ImportLegacy(in); err != nil || !reflect.DeepEqual(c, before) {
		t.Fatal("import is not idempotent", err)
	}
	local, _ := c.Resolve("/repo")
	remote, _ := c.Resolve("ssh://host/repo")
	if local == remote || len(c.Entries) != 4 {
		t.Fatal("local and remote path collision")
	}
	linked, _ := c.Resolve("/linked")
	in.Repositories = []LegacyRepository{{Location: "/repo", Path: "/repo", Identity: "/repo/.git", Observed: true}, {Location: "/linked", Path: "/linked", Identity: "/repo/.git", Observed: true}}
	if err := c.ImportLegacy(in); err != nil {
		t.Fatal(err)
	}
	got, _ := c.Resolve("/linked")
	oldEntry, _ := c.Resolve(linked.EntryID)
	oldSource, _ := c.Resolve(linked.SourceID)
	if got != local || oldEntry != local || oldSource != local || len(c.Entries) != 3 {
		t.Fatal("linked worktree alias/old IDs not preserved", c)
	}
	if source := c.Entries[local.EntryID].Sources[local.SourceID]; !source.TargetObserved || len(source.WorktreeLocations) != 2 || source.Local.Path != "/repo" {
		t.Fatal(source)
	}
	// Revisiting old legacy locations must not resurrect merged provisional IDs.
	if err := c.ImportLegacy(legacyFixture()); err != nil || len(c.Entries) != 3 {
		t.Fatal("repeat import resurrected linked entry", err)
	}
	changed := c.Clone()
	if err := c.ImportLegacy(LegacySnapshot{Repositories: []LegacyRepository{{Location: "/repo", Path: "/repo", Identity: "/other/.git", Observed: true}}}); err == nil || !reflect.DeepEqual(changed, c) {
		t.Fatal("changed target silently rebound or failed mutation leaked")
	}
}

func TestImportDoesNotUndoArchiveOrMergeManagedEntries(t *testing.T) {
	c := New()
	in := legacyFixture()
	if err := c.ImportLegacy(in); err != nil {
		t.Fatal(err)
	}
	r, _ := c.Resolve("/repo")
	e := c.Entries[r.EntryID]
	e.Name, e.Favorite, e.Archived = "My repository", true, true
	c.Entries[e.ID] = e
	if err := c.ImportLegacy(in); err != nil || !c.Entries[e.ID].Archived || c.Entries[e.ID].Name != "My repository" {
		t.Fatal(err, c)
	}
	// A second independently managed entry must not be discarded on discovery.
	linked, _ := c.Resolve("/linked")
	v := c.Entries[linked.EntryID]
	v.Group = "work"
	c.Entries[v.ID] = v
	in.Repositories = []LegacyRepository{{Location: "/repo", Path: "/repo", Identity: "/common", Observed: true}, {Location: "/linked", Path: "/linked", Identity: "/common", Observed: true}}
	before := c.Clone()
	if err := c.ImportLegacy(in); err == nil || !reflect.DeepEqual(before, c) {
		t.Fatal("managed entry merged or partial import leaked")
	}
}

func TestStoreAtomicFailureLockSnapshotAndRetry(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if other, err := Open(dir); err == nil {
		other.Close()
		t.Fatal("second writer allowed")
	}
	backup := map[string][]byte{"settings.json": []byte(`{"untouched":true}`), "session.json": []byte(`{"draft":"keep"}`)}
	importer := func(c *Catalog) error { return c.ImportLegacy(legacyFixture()) }
	// Deterministic rename failure; works even when tests run as an administrator.
	if err := os.Mkdir(filepath.Join(dir, "catalog.json"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(0, backup, importer); err == nil || s.Snapshot().Revision != 0 {
		t.Fatal("failed write committed in-memory state")
	}
	if err := os.Remove(filepath.Join(dir, "catalog.json")); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(0, backup, importer); err != nil {
		t.Fatal(err)
	}
	for name, want := range backup {
		got, err := os.ReadFile(filepath.Join(dir, "catalog-legacy-backup", name))
		if err != nil || string(got) != string(want) {
			t.Fatal("backup changed", name, err)
		}
	}
	if err := s.Update(0, nil, importer); !errors.Is(err, ErrConflict) {
		t.Fatal("stale write accepted", err)
	}
	first := s.Snapshot()
	if err := s.Update(first.Revision, nil, importer); err != nil || s.Snapshot().Revision != first.Revision {
		t.Fatal("no-op increments revision", err)
	}
	data, _ := json.Marshal(first)
	ref, _ := first.Resolve("/repo")
	e := first.Entries[ref.EntryID]
	so := e.Sources[ref.SourceID]
	so.Local.Path = "/changed"
	so.WorktreeLocations[0] = "/changed"
	delete(first.Aliases, "/repo")
	if after, _ := json.Marshal(s.Snapshot()); string(data) != string(after) {
		t.Fatal("snapshot aliases store")
	}
	s.Close()
	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	if got, _ := json.Marshal(reopened.Snapshot()); string(got) != string(data) {
		t.Fatal("reopen differs")
	}
	if err := s.Update(1, nil, importer); err == nil {
		t.Fatal("closed store writable")
	}
}

func TestStoreRejectsUnsupportedAndCorruptWithoutOverwriting(t *testing.T) {
	for _, raw := range []string{`{}`, `null`, `{"version":999}`, `{"version":1,"entries":null}`, `{"version":1} {}`, `not JSON`} {
		t.Run(raw, func(t *testing.T) {
			dir := t.TempDir()
			name := filepath.Join(dir, "catalog.json")
			if err := os.WriteFile(name, []byte(raw), 0600); err != nil {
				t.Fatal(err)
			}
			if s, err := Open(dir); err == nil {
				s.Close()
				t.Fatal("unsupported data accepted")
			}
			got, _ := os.ReadFile(name)
			if string(got) != raw {
				t.Fatal("input overwritten")
			}
			// A failed open must not retain the writer lock.
			if err := os.Remove(name); err != nil {
				t.Fatal(err)
			}
			s, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			s.Close()
		})
	}
}

func TestStoreConcurrentRevisionAndSnapshots(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Update(0, nil, func(c *Catalog) error { return c.ImportLegacy(legacyFixture()) }); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			for range 12 {
				v := s.Snapshot()
				_ = s.Update(v.Revision, nil, func(c *Catalog) error {
					r, _ := c.Resolve("/repo")
					e := c.Entries[r.EntryID]
					e.Favorite = !e.Favorite
					c.Entries[e.ID] = e
					return nil
				})
			}
		})
	}
	wg.Wait()
	if err := s.Snapshot().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestStoreRejectsIncompleteMigrationBackupAndInvalidCandidates(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := os.Mkdir(filepath.Join(dir, "catalog-legacy-backup"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(0, nil, func(c *Catalog) error { return c.ImportLegacy(legacyFixture()) }); err == nil {
		t.Fatal("incomplete backup trusted")
	}
	if s.Snapshot().LegacyImported {
		t.Fatal("failed migration receipt committed")
	}
	if _, err := os.Stat(filepath.Join(dir, "catalog.json")); !os.IsNotExist(err) {
		t.Fatal("failed migration wrote catalog")
	}
	if err := os.Remove(filepath.Join(dir, "catalog-legacy-backup")); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(0, nil, func(c *Catalog) error { return c.ImportLegacy(legacyFixture()) }); err != nil {
		t.Fatal(err)
	}
	before := s.Snapshot()
	for _, mutate := range []func(*Catalog){
		func(c *Catalog) {
			e := c.Executions[LocalDefaultExecution]
			e.Git = "arbitrary command"
			c.Executions[e.ID] = e
		},
		func(c *Catalog) { c.Aliases["missing"] = Reference{"missing", "missing"} },
		func(c *Catalog) {
			r, _ := c.Resolve("/repo")
			e := c.Entries[r.EntryID]
			v := e.Sources[r.SourceID]
			v.SSH = &SSHLocation{Path: "/repo"}
			e.Sources[v.ID] = v
			c.Entries[e.ID] = e
		},
		func(c *Catalog) {
			r, _ := c.Resolve("/repo")
			other, _ := c.Resolve("/offline")
			c.Aliases[r.EntryID] = other
		},
	} {
		if err := s.Update(before.Revision, nil, func(c *Catalog) error { mutate(c); return nil }); err == nil {
			t.Fatal("invalid candidate saved")
		}
		if !reflect.DeepEqual(before, s.Snapshot()) {
			t.Fatal("invalid candidate leaked into saved state")
		}
	}
}
