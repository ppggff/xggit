package gitread

import (
	"reflect"
	"testing"
)

func TestReadComparisonHistoryShowsExclusiveCommitsAndSharedBoundary(t *testing.T) {
	dir, git := fixture(t)
	write(t, dir, "root.txt", "root\n")
	git("add", ".")
	git("commit", "-m", "root")
	root := git("rev-parse", "HEAD")
	write(t, dir, "shared.txt", "base\n")
	git("add", ".")
	git("commit", "-m", "base")
	base := git("rev-parse", "HEAD")
	git("switch", "-c", "old-side")
	write(t, dir, "shared.txt", "old\n")
	git("commit", "-am", "old change")
	old := git("rev-parse", "HEAD")
	git("switch", "main")
	write(t, dir, "new.txt", "new\n")
	git("add", ".")
	git("commit", "-m", "new file")
	write(t, dir, "shared.txt", "new version\n")
	git("commit", "-am", "new change")
	next := git("rev-parse", "HEAD")
	repo, err := Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	result, err := repo.ReadComparisonHistory(t.Context(), old, next, nil)
	if err != nil || result.OldCount != 1 || result.NewCount != 2 || len(result.Rows) != 5 {
		t.Fatal(result, err)
	}
	sides := map[string]string{}
	for _, row := range result.Rows {
		sides[row.Commit.OID] = row.Side
	}
	if sides[base] != "common" || sides[root] != "common" || sides[old] != "old" || sides[next] != "new" {
		t.Fatal(sides)
	}
	filtered, err := repo.ReadComparisonHistory(t.Context(), old, next, []string{"shared.txt"})
	if err != nil || filtered.OldCount != 1 || filtered.NewCount != 1 || len(filtered.Rows) != 2 {
		t.Fatal(filtered, err)
	}
	reversed, err := repo.ReadComparisonHistory(t.Context(), next, old, nil)
	if err != nil || reversed.OldCount != 2 || reversed.NewCount != 1 {
		t.Fatal(reversed, err)
	}
	for _, row := range reversed.Rows {
		sides[row.Commit.OID] = row.Side
	}
	if !reflect.DeepEqual([]string{sides[old], sides[next], sides[base]}, []string{"new", "old", "common"}) {
		t.Fatal(sides)
	}
}
