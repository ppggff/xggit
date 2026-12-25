package sourceaccess

import (
	"testing"

	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func example() (repocatalog.Catalog, repocatalog.Reference, repocatalog.Reference) {
	c := repocatalog.New()
	c.Executions[repocatalog.LocalDefaultExecution] = repocatalog.ExecutionProfile{ID: repocatalog.LocalDefaultExecution, Backend: repocatalog.LocalGit, Git: "/catalog/git"}
	c.Executions["own"] = repocatalog.ExecutionProfile{ID: "own", Backend: repocatalog.LocalGit, Git: "/own/git"}
	c.Executions["far"] = repocatalog.ExecutionProfile{ID: "far", Backend: repocatalog.SSHGit, Git: "/far/git", Python: "/far/python", Adapter: "ssh-helper"}
	c.Connections["server"] = repocatalog.ConnectionProfile{ID: "server", Host: "host", User: "user", Port: 22}
	c.Entries["local"] = repocatalog.Entry{ID: "local", DefaultSourceID: "here", Sources: map[string]repocatalog.Source{
		"here": {ID: "here", Kind: repocatalog.LocalGit, Local: &repocatalog.LocalLocation{Path: "/r"}, ExecutionID: repocatalog.LocalDefaultExecution},
	}}
	c.Entries["remote"] = repocatalog.Entry{ID: "remote", DefaultSourceID: "there", Sources: map[string]repocatalog.Source{
		"there": {ID: "there", Kind: repocatalog.SSHGit, SSH: &repocatalog.SSHLocation{ConnectionID: "server", Path: "/r"}, ExecutionID: "far"},
	}}
	return c, repocatalog.Reference{EntryID: "local", SourceID: "here"}, repocatalog.Reference{EntryID: "remote", SourceID: "there"}
}

func edit(c repocatalog.Catalog, ref repocatalog.Reference, change func(*repocatalog.Source)) repocatalog.Catalog {
	c = c.Clone()
	s := c.Entries[ref.EntryID].Sources[ref.SourceID]
	change(&s)
	c.Entries[ref.EntryID].Sources[ref.SourceID] = s
	return c
}

func TestHowASourceIsReached(t *testing.T) {
	c, local, remote := example()
	application := gitread.Executor{Executable: "/app/git"}
	server := gitread.SSHConfig{Host: "host", User: "user", Port: 22}
	far := server
	far.Git, far.Python, far.Adapter = "/far/git", "/far/python", "ssh-helper"
	for name, x := range map[string]struct {
		c        repocatalog.Catalog
		ref      repocatalog.Reference
		location string
		executor gitread.Executor
	}{
		"application": {c, local, "/r", application},
		"own program": {edit(c, local, func(s *repocatalog.Source) { s.ExecutionID = "own" }), local, "/r", gitread.Executor{Executable: "/own/git"}},
		"server":      {c, remote, server.Location("/r"), gitread.Executor{SSH: far}},
	} {
		location := Location(x.c, x.c.Entries[x.ref.EntryID].Sources[x.ref.SourceID])
		executor, err := Executor(x.c, x.ref, application)
		if location != x.location || executor != x.executor || err != nil {
			t.Error(name, location, executor, err)
		}
	}
	for want, x := range map[string]struct {
		ref    repocatalog.Reference
		change func(*repocatalog.Source)
	}{
		"执行配置不适用于此来源": {local, func(s *repocatalog.Source) { s.ExecutionID = "far" }},
		"无效仓库来源类型":    {remote, func(s *repocatalog.Source) { s.SSH = nil }},
		"连接配置不存在":     {remote, func(s *repocatalog.Source) { s.SSH.ConnectionID = "gone" }},
	} {
		if _, err := Executor(edit(c, x.ref, x.change), x.ref, application); err == nil || err.Error() != want {
			t.Error(want, err)
		}
	}
	if _, err := Executor(edit(c, local, func(s *repocatalog.Source) { s.ExecutionID = "gone" }), local, application); err == nil {
		t.Error("ran without a profile")
	}
	if _, err := Executor(c, repocatalog.Reference{EntryID: "local", SourceID: "gone"}, application); err == nil || err.Error() != "仓库来源不存在" {
		t.Error(err)
	}
}

func TestKeyChangesWithTheReading(t *testing.T) {
	c, local, remote := example()
	for name, x := range map[string]struct {
		ref    repocatalog.Reference
		change func(*repocatalog.Catalog)
		same   bool
	}{
		"name": {local, func(c *repocatalog.Catalog) {
			e := c.Entries["local"]
			e.Name, e.LastOpened, e.Order = "x", 9, 9
			c.Entries["local"] = e
		}, true},
		"another": {local, func(c *repocatalog.Catalog) { p := c.Executions["own"]; p.Git = "x"; c.Executions["own"] = p }, true},
		"source": {local, func(c *repocatalog.Catalog) {
			*c = edit(*c, local, func(s *repocatalog.Source) { s.Local.Path = "/x" })
		}, false},
		"program": {local, func(c *repocatalog.Catalog) {
			p := c.Executions[repocatalog.LocalDefaultExecution]
			p.Git = "x"
			c.Executions[p.ID] = p
		}, false},
		"connection": {remote, func(c *repocatalog.Catalog) { p := c.Connections["server"]; p.Port = 9; c.Connections["server"] = p }, false},
		"default":    {local, func(c *repocatalog.Catalog) { e := c.Entries["local"]; e.DefaultSourceID = "x"; c.Entries["local"] = e }, false},
	} {
		next := c.Clone()
		x.change(&next)
		if was, now := Key(c, x.ref), Key(next, x.ref); was == "" || now == "" || (was == now) != x.same {
			t.Error(name, was == now)
		}
	}
	for name, change := range map[string]func(*repocatalog.Catalog){
		"archived":      func(c *repocatalog.Catalog) { e := c.Entries["remote"]; e.Archived = true; c.Entries["remote"] = e },
		"no entry":      func(c *repocatalog.Catalog) { delete(c.Entries, "remote") },
		"no source":     func(c *repocatalog.Catalog) { delete(c.Entries["remote"].Sources, "there") },
		"no profile":    func(c *repocatalog.Catalog) { delete(c.Executions, "far") },
		"no connection": func(c *repocatalog.Catalog) { delete(c.Connections, "server") },
	} {
		next := c.Clone()
		if change(&next); Key(next, remote) != "" {
			t.Error("can be read:", name)
		}
	}
}
