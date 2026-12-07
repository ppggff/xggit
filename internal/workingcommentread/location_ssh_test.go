package workingcommentread

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
	"xggit/internal/collaboration"
	"xggit/internal/gitread"
)

func TestWorkingCommentLocationsRealSSH(t *testing.T) {
	fixture := os.Getenv("XGGIT_APP_SSH_FIXTURE")
	if fixture == "" {
		t.Skip("requires an owned SSH test fixture")
	}
	var f struct{ Host, Root, Repo, Git string }
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &f); err != nil ||
		f.Host != os.Getenv("XGGIT_TEST_SSH_HOST") || (gitread.SSHConfig{Host: f.Host}).Validate() != nil || !strings.HasPrefix(f.Root, "/tmp/xggit-k5b.") || strings.ContainsAny(strings.TrimPrefix(f.Root, "/tmp/xggit-k5b."), "/\x00\r\n") ||
		strings.ContainsAny(f.Root, "'\n\r") || f.Repo != f.Root+"/repository" || f.Git != f.Root+"/controlled-git" {
		t.Fatal("invalid owned SSH fixture", err)
	}
	remote := func(script string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, "/usr/bin/ssh", "-T", "-o", "BatchMode=yes", "-o", "ControlMaster=no", "-o", "ControlPath=none", f.Host, "/bin/sh -s")
		cmd.Stdin = strings.NewReader(script)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("owned remote fixture: %v: %s", err, output)
		}
		return string(output)
	}
	if strings.TrimSpace(remote("cat '"+f.Root+"/owner'")) != "xggit-owned-k5b" {
		t.Fatal("missing fixture ownership marker")
	}
	setMode := func(mode string) { remote("printf '%s\\n' '" + mode + "' > '" + f.Root + "/mode'") }
	setMode("normal")
	t.Cleanup(func() {
		setMode("normal")
		remote("git -C '" + f.Repo + "' restore --source=HEAD --staged --worktree -- notes.txt")
	})
	remote("printf 'location to preserve\\n' > '" + f.Repo + "/notes.txt'")
	endpoint := gitread.SSHConfig{Host: f.Host, Git: f.Git}
	ctx, cancel := context.WithTimeout(gitread.WithSSH(context.Background(), endpoint), 60*time.Second)
	defer cancel()
	repo, err := gitread.Open(ctx, endpoint.Location(f.Repo))
	if err != nil {
		t.Fatal(err)
	}
	anchor := collaboration.Anchor{Kind: "line", Worktree: repo.Location(), Source: "unstaged", Path: "notes.txt", Side: "new", Line: 1, EndLine: 1, Context: collaboration.Hash("location to preserve\n")}
	read := func() Location { return Read(ctx, repo, map[string]collaboration.Anchor{"test": anchor})["test"] }
	if got := read(); got.Status != "current" || got.Line != 1 {
		t.Fatal("original location", got)
	}
	setMode("fail")
	if got := read(); got.Status != "" && got.Status != "pending" {
		t.Fatal("remote read failure produced a definitive location", got)
	}
	setMode("normal")
	remote("printf 'shifted\\nlocation to preserve\\n' > '" + f.Repo + "/notes.txt'")
	if got := read(); got.Status != "current" || got.Line != 2 {
		t.Fatal("relocation after remote recovery", got)
	}
	remote("git -C '" + f.Repo + "' add -- notes.txt")
	if got := read(); got.Status != "history" {
		t.Fatal("staging did not remove the original scope", got)
	}
	anchor.Source = "staged"
	if got := read(); got.Status != "current" || got.Line != 2 {
		t.Fatal("staged scope lookup", got)
	}
}
