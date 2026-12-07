package app

import (
	"path/filepath"
	"testing"
	"xggit/internal/gitread"
	"xggit/internal/workspacenav"
)

func TestRepositoryLabelsDisambiguateWithoutChangingIdentity(t *testing.T) {
	makeSession := func(path string) *session {
		return &session{repo: &gitread.Repo{Path: path, Common: filepath.Join(path, ".git")}}
	}
	a, b, c := makeSession("/work/xggit"), makeSession("/archive/xggit"), makeSession("/work/other")
	labels := repositoryLabels(workspacenav.Of(a, b, c))
	if labels[a] != "xggit · work" || labels[b] != "xggit · archive" || labels[c] != "other" {
		t.Fatal(labels)
	}
	b.repo.Path = "/archive/work/xggit"
	b.repo.Common = b.repo.Path + "/.git"
	labels = repositoryLabels(workspacenav.Of(a, b))
	if labels[a] == labels[b] {
		t.Fatal("nested duplicate parents")
	}
	a.displayName, b.displayName = "Alias", "Alias"
	labels = repositoryLabels(workspacenav.Of(a, b))
	if labels[a] == labels[b] || a.displayName != "Alias" {
		t.Fatal("alias collision changed identity")
	}
	if repositoryLabels(workspacenav.Of(a))[a] != "Alias" {
		t.Fatal("closed collision remained")
	}
}
func TestRepositoryLabelsSeparateRemoteUsersAndPorts(t *testing.T) {
	a := &session{repo: &gitread.Repo{Path: "/work/repo", Common: "/work/repo/.git", Endpoint: gitread.SSHConfig{Host: "host", User: "alice"}}}
	if a.current() == nil {
		a.pages = workspacenav.Of(newPage(a.repo, "history", "history"))
	}
	b := &session{repo: &gitread.Repo{Path: "/work/repo", Common: "/work/repo/.git", Endpoint: gitread.SSHConfig{Host: "host", User: "bob", Port: 2222}}}
	if b.current() == nil {
		b.pages = workspacenav.Of(newPage(b.repo, "history", "history"))
	}
	labels := repositoryLabels(workspacenav.Of(a, b))
	if labels[a] == labels[b] {
		t.Fatal("remote identity collision", labels)
	}
}
