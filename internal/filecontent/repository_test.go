package filecontent

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"xggit/internal/gitread"
)

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1", "GIT_AUTHOR_NAME=Content", "GIT_AUTHOR_EMAIL=content@example.test", "GIT_COMMITTER_NAME=Content", "GIT_COMMITTER_EMAIL=content@example.test")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(args, err, string(out))
	}
}

func write(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
		t.Fatal(err)
	}
}

// repository holds two commits; the comparison is between them.
func repository(t *testing.T) (*gitread.Repo, gitread.Comparison) {
	t.Helper()
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	write(t, dir, "README.md", []byte("# First\n"))
	write(t, dir, "other.txt", []byte("old\n"))
	write(t, dir, "moved.txt", []byte("one\ntwo\nthree\nfour\n"))
	write(t, dir, "gone.txt", []byte("gone\n"))
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "First")
	write(t, dir, "README.md", []byte("# Second\n\n```mermaid\ngraph TD\n```\n"))
	write(t, dir, "other.txt", []byte("new\n"))
	write(t, dir, "empty.txt", nil)
	write(t, dir, "data.bin", []byte{0, 1, 2})
	gitIn(t, dir, "mv", "moved.txt", "renamed.txt")
	gitIn(t, dir, "rm", "-q", "gone.txt")
	gitIn(t, dir, "add", ".")
	gitIn(t, dir, "commit", "-qm", "Second")
	r, err := gitread.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	commit, err := r.Commit(r.Context(t.Context()), r.Head)
	if err != nil || len(commit.Parents) != 1 {
		t.Fatal(commit, err)
	}
	return r, gitread.Comparison{Old: commit.Parents[0], New: r.Head}
}
