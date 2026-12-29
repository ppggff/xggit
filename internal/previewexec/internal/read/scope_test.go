package read

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"xggit/internal/previewresource"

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

// A client may cancel while the resource owner is waiting for Git, before
// the final result can be sent. Do not rely on a race at the point of reply.
func TestInFlightResourceStopsWithItsCallerOrViewport(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("requires a POSIX executable fixture")
	}
	for _, signal := range []string{"caller", "viewport"} {
		t.Run(signal, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			git := filepath.Join(root, "blocked-git")
			// The process is replaced by sleep so cancellation cannot leave a child.
			if err := os.WriteFile(git, []byte("#!/bin/sh\n: > \"$0.started\"\nexec /bin/sleep 15\n"), 0700); err != nil {
				t.Fatal(err)
			}
			s, err := New(&gitread.Repo{Path: root}, gitread.NewBinding(gitread.Executor{Executable: git}), strings.Repeat("a", 40), "README.md", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			canceled, hidden, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
			reply := make(chan previewresource.Response, 1)
			go func() {
				defer close(done)
				s.serve(previewresource.Request{Kind: previewresource.Image, Destination: "asset.png", Deadline: time.Now().Add(10 * time.Second).UnixNano(), Canceled: canceled, Hidden: hidden, Reply: reply})
			}()
			until := time.After(5 * time.Second)
			for {
				if _, err := os.Stat(git + ".started"); err == nil {
					break
				}
				select {
				case <-done:
					t.Fatal("read ended before the fixture started")
				case <-until:
					t.Fatal("read did not reach the Git process")
				case <-time.After(2 * time.Millisecond):
				}
			}
			if signal == "caller" {
				close(canceled)
			} else {
				close(hidden)
			}
			select {
			case <-done:
			case <-until:
				t.Fatal("request outlived cancellation")
			}
			select {
			case res := <-reply:
				if res.Code != "canceled" || res.Bitmap != nil {
					t.Fatalf("late result: %v", res.Code)
				}
			default:
				if signal == "viewport" {
					t.Fatal("hidden viewport did not settle its slot")
				}
			}
		})
	}
}

// An unbuffered reply with no consumer removes the scheduling race
// between a successful send and cancellation after the reader has gone.
func TestAbandonedResourceReplyDoesNotBlockShutdown(t *testing.T) {
	for _, shutdown := range []bool{true, false} {
		s, err := New(&gitread.Repo{Path: t.TempDir()}, gitread.NewBinding(gitread.Executor{Executable: "/must-not-run/git"}), "HEAD", "doc.md", nil)
		if err != nil {
			t.Fatal(err)
		}
		canceled := make(chan struct{})
		if shutdown {
			s.Close()
		} else {
			close(canceled)
		}
		done := make(chan struct{})
		go func() {
			defer close(done)
			s.serve(previewresource.Request{Deadline: time.Now().Add(-time.Second).UnixNano(), Canceled: canceled, Reply: make(chan previewresource.Response)})
		}()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			s.Close()
			t.Fatal("abandoned reply held resource worker", shutdown)
		}
		s.Close()
		<-s.Done()
	}
}
