package read

import (
	"context"
	"errors"
	"testing"
	"time"

	"xggit/internal/gitread"
)

func TestUnpublishedScopeNeverStartsAndCloseSettlesClient(t *testing.T) {
	s, err := New(&gitread.Repo{Path: t.TempDir()}, gitread.NewBinding(gitread.Executor{Executable: "/must-not-run/git"}), "HEAD", "README.md", nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Client().Active() {
		t.Fatal("unaccepted reading was active")
	}
	if _, err := s.Client().LoadImage("image.png"); !errors.Is(err, context.Canceled) || len(s.requests) != 0 {
		t.Fatal("prepared scope admitted resource request", err)
	}
	s.Close()
	select {
	case <-s.Done():
	case <-time.After(time.Second):
		t.Fatal("scope failed to release")
	}

}

func TestScopeRequiresTargetBindingAndUsesDetachedDescriptor(t *testing.T) {
	r := &gitread.Repo{Path: t.TempDir(), Head: "original", Common: "common", Endpoint: gitread.SSHConfig{Host: "original-host"}}
	for _, args := range []struct {
		repo      *gitread.Repo
		binding   *gitread.Binding
		rev, path string
	}{{nil, gitread.NewBinding(gitread.Executor{}), "HEAD", "README.md"}, {r, nil, "HEAD", "README.md"}, {r, gitread.NewBinding(gitread.Executor{}), "", "README.md"}, {r, gitread.NewBinding(gitread.Executor{}), "HEAD", ""}} {
		if s, err := New(args.repo, args.binding, args.rev, args.path, nil); err == nil || s != nil {
			t.Fatal("missing read contract accepted")
		}
	}
	if s, err := New(r, gitread.NewBinding(gitread.Executor{}), "HEAD", "README.md", nil); err == nil || s != nil {
		t.Fatal("foreign binding accepted")
	}
	s, err := New(r, gitread.NewBinding(gitread.Executor{SSH: r.Endpoint}), "HEAD", "README.md", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r.Path, r.Head, r.Endpoint.Host = "replacement", "other", "other-host"
	if s.repo.Path == r.Path || s.repo.Head == r.Head || s.repo.Endpoint.Host == r.Endpoint.Host {
		t.Fatal("reading shared mutable owner descriptor")
	}
}
