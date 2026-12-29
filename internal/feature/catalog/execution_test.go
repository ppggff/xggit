package catalog

import (
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/repocatalog"
)

func TestExecutorSeparatesIndependentAndInheritedSources(t *testing.T) {
	var bare Engine
	current := gitread.Executor{Executable: "applied"}
	saved := gitread.SSHConfig{Host: "host", User: "user", Git: "profile-git"}
	prior := gitread.Executor{Executable: "old", SSH: saved}
	prior.SSH.Git = "old-git"
	cfg := LocationConfig{Application: current, Profiles: map[string]gitread.SSHConfig{saved.ID(): saved}}
	missing := func(string) (repocatalog.Reference, bool) { return repocatalog.Reference{}, false }
	location := saved.Location("/repo")
	if got, err := bare.Independent(cfg, location, missing); err != nil || got.SSH != saved || got.Executable != "applied" {
		t.Fatal(got, err)
	}
	if got, err := bare.Independent(cfg, "ssh://", missing); err == nil || got != (gitread.Executor{}) {
		t.Fatal(got, err)
	}
	if got := bare.ForTask(cfg, "", nil, "", nil); got != current {
		t.Fatal(got)
	}
	if got := bare.ForTask(cfg, "", &prior, "", nil); got != prior {
		t.Fatal(got)
	}
	if got := bare.ForTask(cfg, location, &prior, "", missing); got != prior {
		t.Fatal(got)
	}
	if got := bare.ForTask(cfg, location, nil, "", missing); got.SSH != saved || got.Executable != "applied" {
		t.Fatal(got)
	}
	if got := bare.ForTask(cfg, "ssh://other/work", &prior, "", missing); got.SSH.Host != "other" || got.SSH.Git != "" {
		t.Fatal(got)
	}
	if got := bare.ForTask(cfg, "/local", &prior, "", missing); got.SSH.Host != "" || got.Executable != "old" {
		t.Fatal(got)
	}
	h := newHost(t)
	calls := 0
	lookup := func(string) (repocatalog.Reference, bool) {
		calls++
		return repocatalog.Reference{EntryID: "alpha", SourceID: "a-main"}, true
	}
	fresh, err := h.engine.Independent(cfg, "/alpha", lookup)
	if err != nil {
		t.Fatal(err)
	}
	if got := h.engine.ForTask(cfg, "/alpha", &prior, "a-main", lookup); got != prior || calls != 2 {
		t.Fatal(got, calls)
	}
	if got := h.engine.ForTask(cfg, "/alpha", &prior, "other", lookup); got != fresh || calls != 3 {
		t.Fatal(got, calls)
	}
	if _, err := bare.Independent(cfg, "/alpha", lookup); err == nil {
		t.Fatal("independent read must fail")
	}
	if got := bare.ForTask(cfg, "/alpha", nil, "", lookup); got != current {
		t.Fatal(got)
	}
}
