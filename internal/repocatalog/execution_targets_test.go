package repocatalog

import "testing"

func TestExecutionProbeTargetsFrozenConnectionsAndOrder(t *testing.T) {
	c := New()
	c.Connections["b"] = ConnectionProfile{ID: "b", Host: "b-host", Port: 2222}
	c.Connections["a"] = ConnectionProfile{ID: "a", Host: "a-host"}
	c.Entries["entry"] = Entry{ID: "entry", Sources: map[string]Source{"second": {ID: "second", ExecutionID: "shared", SSH: &SSHLocation{ConnectionID: "b"}}, "first": {ID: "first", ExecutionID: "shared", SSH: &SSHLocation{ConnectionID: "a"}}, "third": {ID: "third", ExecutionID: "shared", SSH: &SSHLocation{ConnectionID: "a"}}}}
	p := ExecutionProfile{ID: "shared", Backend: SSHGit, Git: "controlled-git", Python: "python3", Adapter: "ssh-helper"}
	targets, err := c.ExecutionProbeTargets(p, "b")
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 2 || targets[0].ConnectionID != "a" || targets[1].ConnectionID != "b" || targets[1].Port != 2222 || targets[0].Git != p.Git {
		t.Fatal(targets)
	}
	conn := c.Connections["a"]
	conn.Host = "changed"
	c.Connections["a"] = conn
	if targets[0].Host != "a-host" {
		t.Fatal("target aliases catalog")
	}
	targets[0].Git = "outside"
	if p.Git != "controlled-git" {
		t.Fatal("target aliases profile")
	}
	if _, err = c.ExecutionProbeTargets(ExecutionProfile{Backend: SSHGit}, ""); err == nil {
		t.Fatal("missing remote target accepted")
	}
	if _, err = c.ExecutionProbeTargets(p, "missing"); err == nil {
		t.Fatal("missing connection accepted")
	}
	local, err := c.ExecutionProbeTargets(ExecutionProfile{Backend: LocalGit, Git: "/local/git"}, "missing")
	if err != nil || len(local) != 1 || local[0].Host != "" || local[0].Git != "/local/git" {
		t.Fatal(local, err)
	}
}
