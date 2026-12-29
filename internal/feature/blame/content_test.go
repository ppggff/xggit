package blame

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"xggit/internal/historyread"

	"xggit/internal/gitread"
)

func repository(t *testing.T) *gitread.Repo {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\ntwo\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"init", "-qb", "main"}, {"add", "a.txt"}, {"-c", "user.name=Ann", "-c", "user.email=ann@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "commit", "-qm", "first"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	repo, err := gitread.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestReadingAFile(t *testing.T) {
	repo := repository(t)
	target := Target{Location: repo.Location(), Revision: repo.Head, Path: "a.txt"}
	from, content, err := Read(t.Context(), repo, "", target)
	if err != nil || from != repo || len(content.Lines()) != 2 || content.Lines()[1].Text != "two" || content.Lines()[1].OID != repo.Head || content.document.Len() != 2 {
		t.Fatal(from, content.Lines(), err)
	}
	target.Path = "missing.txt"
	if _, content, err = Read(t.Context(), repo, "", target); err == nil || content.Lines() != nil {
		t.Fatal("a file that is not there", content.Lines(), err)
	}
}

func TestReadingASavedPageFindsItsRepositoryAgain(t *testing.T) {
	repo, other := repository(t), repository(t)
	target := Target{Location: repo.Location(), Revision: repo.Head, Path: "a.txt", Unverified: true}
	from, content, err := Read(t.Context(), nil, repo.Identity(), target)
	if err != nil || from == nil || from.Identity() != repo.Identity() || len(content.Lines()) != 2 || content.document.Len() != 2 {
		t.Fatal(from, content.Lines(), err)
	}
	if _, content, err = Read(t.Context(), nil, other.Identity(), target); err == nil || content.Lines() != nil {
		t.Fatal("the location belongs to another repository now", content.Lines(), err)
	}
}

func TestTakeFixedTransfersOnlyTheBlameResult(t *testing.T) {
	result := historyread.FixedFileResult{Repo: &gitread.Repo{Path: "checked"}, Lines: []gitread.BlameLine{{Line: 1, Text: "first"}}}
	request := historyread.FixedFileRequest{Kind: "file", Location: "request", Revision: "rev", Path: "path"}
	if _, _, ok := TakeFixed(request, &result); ok || len(result.Lines) != 1 {
		t.Fatal(ok, result.Lines)
	}
	request.Kind = "blame"
	first := &result.Lines[0]
	target, data, ok := TakeFixed(request, &result)
	if !ok || result.Lines != nil || data.Len() != 1 || &data.lines[0] != first || target.Location != "checked" || target.Path != "path" || target.Revision != "rev" || target.Row != -1 {
		t.Fatal(ok, target, data.Len())
	}
	exported := data.Lines()
	exported[0].Text = "edit"
	if data.Lines()[0].Text != "first" {
		t.Fatal("mutable view of the transferred document")
	}
	if _, empty, ok := TakeFixed(request, &result); !ok || empty.Len() != 0 {
		t.Fatal(ok, empty.Len())
	}
}
