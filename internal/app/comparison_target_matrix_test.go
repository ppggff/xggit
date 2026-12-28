package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"xggit/internal/feature/navigator"

	"xggit/internal/automation"
	"xggit/internal/cmdexec"
)

// Keep both path identities explicit. A command receipt alone cannot prove
// that the reader displays the requested side or even the requested pair.
func TestComparisonTargetMatrix(t *testing.T) {
	for _, file := range []struct{ kind, old, new string }{
		{"modify", "README.md", "README.md"},
		{"rename", "other.txt", "renamed.txt"},
		{"edit-rename", "first.txt", "last.txt"},
		{"add", "", "added.txt"},
		{"delete", "deleted.txt", ""},
		{"whole", "", ""},
	} {
		for _, side := range []string{"old", "new"} {
			if side == "old" && file.old == "" || side == "new" && file.new == "" && file.kind != "whole" {
				continue
			}
			t.Run(file.kind+"/"+side, func(t *testing.T) {
				a, origin, wait, req, _ := cliUIFixture(t)
				s := a.current()
				dir := origin.repo.Path
				write := func(path, text string) {
					t.Helper()
					if err := os.WriteFile(filepath.Join(dir, path), []byte(text), 0600); err != nil {
						t.Fatal(err)
					}
				}
				commit := func(msg string) string {
					t.Helper()
					creationGit(t, dir, "add", ".")
					creationGit(t, dir, "commit", "-m", msg)
					id, err := origin.repo.Resolve(t.Context(), "HEAD")
					if err != nil {
						t.Fatal(err)
					}
					return id
				}
				stable := strings.Repeat("stable line\n", 40)
				write("first.txt", stable+"before\n")
				write("deleted.txt", "removed\n")
				write("README.md", "prior\n")
				old := commit("before")
				creationGit(t, dir, "mv", "first.txt", "last.txt")
				creationGit(t, dir, "mv", "other.txt", "renamed.txt")
				creationGit(t, dir, "rm", "deleted.txt")
				write("last.txt", stable+"after\n")
				write("added.txt", "added\n")
				write("README.md", "current\n")
				next := commit("after")
				g := automation.GitRequest{Old: old, New: next, Path: file.new, Side: side}
				if g.Path == "" {
					g.Path = file.old
				}
				if file.kind == "whole" {
					g.Side = ""
				}
				open := showFile(t, a, req, wait)
				q := open(g)
				run := func(id string, args cmdexec.Payload) { t.Helper(); readRun(t, a, wait, id, args) }
				check := func(stage string, reverse bool) {
					t.Helper()
					left, right, from, to := old, next, file.old, file.new
					if reverse {
						left, right, from, to = right, left, to, from
					}
					if q.Comparison().Old != left || q.Comparison().New != right {
						t.Fatalf("%s: incorrect comparison %+v", stage, q.Comparison())
					}
					checkComparisonEndpoints(t, q)
					if g.Path == "" {
						if q.SinglePath() != "" || q.files.Len() < 2 {
							t.Fatal(stage, "lost whole comparison")
						}
						return
					}
					name := to
					if name == "" {
						name = from
					}
					if q.SinglePath() != name || q.CurrentPath() != name || q.files.Len() != 1 {
						t.Errorf("%s: single=%q current=%q files=%d want %q", stage, q.SinglePath(), q.CurrentPath(), q.files.Len(), name)
					}
					rev, path := right, to
					if side == "old" {
						rev, path = left, from
					}
					d := cliDisplayedTarget(q)
					if d.Version != rev || d.Path != path || (d.Kind == "diff" && d.Side != side) {
						t.Errorf("%s: got %+v, want %s:%s", stage, d, rev, path)
					}
					if _, err := q.repo.FileEntry(t.Context(), d.Version, d.Path); err != nil {
						t.Fatal(stage, err)
					}
				}
				check("open", false)
				run("page.refresh", cmdexec.Empty{})
				check("refresh", false)
				if g.Path != "" {
					run("detail.mode", compareExample{Mode: "tree"})
					check("tree", false)
					run("detail.mode", compareExample{Mode: "changes"})
					check("changes", false)
				}
				if file.old != "" && file.new != "" {
					run("comparison.swap", cmdexec.Empty{})
					check("swap", true)
					reverse := g
					reverse.Old, reverse.New, reverse.Path = next, old, file.old
					if q.Title() != filepath.Base(file.old) {
						t.Errorf("swapped title = %q", q.Title())
					}
					if q.CommitID() != old {
						t.Fatal("swap left the original commit active")
					}
					if open(reverse) != q {
						t.Fatal("duplicate after swap")
					}
					if file.old != file.new {
						visit := rememberRecentPage(t, a, q)
						if visit.Path != file.old {
							t.Fatal("reverse visit kept the previous filename")
						}
						closePageForTest(t, a, s)
						run("navigation.recent.open", navigatorInput{Target: navigator.RecordID(visit)})
						q = s.current()
						check("reversed recent", true)
						// Earlier builds retained the forward path after swapping.
						stale := rewriteRecentTarget(visit, func(target *navPageTarget) { target.Path = file.new })
						a.prefs.NavigatorRecent = navigator.Records(append(a.prefs.NavigatorRecent.Save(), stale))
						run("navigation.recent.open", navigatorInput{Target: navigator.RecordID(stale)})
						if s.current() != q {
							t.Fatal("legacy rename record opened a duplicate")
						}
						q = dormantReader(t, a, origin, q)
						if open(reverse) != q {
							t.Fatal("reversed comparison not reused after restart")
						}
						check("reversed restart", true)
					}
					run("comparison.swap", cmdexec.Empty{})
					check("double swap", false)
				}
				run("comparison.inspect", compareExample{Target: old})
				saved := capturePage(q)
				run("page.activate", cmdexec.Address{Page: origin.ID()})
				run("page.activate", cmdexec.Address{Page: q.ID()})
				var v navVisit
				for _, item := range a.prefs.NavigatorRecent.All() {
					if item.PageKind == "compare" {
						v = item
						break
					}
				}
				if v.PageTarget == nil || v.PageTarget.Comparison == nil || *v.PageTarget.Comparison != saved.Comparison || v.Path != saved.SinglePath || (v.Path != "" && v.PageTarget.Side != saved.Side) {
					t.Fatalf("inspection changed recent target: %+v, want %+v %s", v.PageTarget, saved.Comparison, saved.SinglePath)
				}
				closePageForTest(t, a, s)
				run("navigation.recent.open", navigatorInput{Target: navigator.RecordID(v)})
				q = s.current()
				check("recent", false)
				if open(g) != q {
					t.Fatal("duplicate after recent")
				}
				q = dormantReader(t, a, origin, q)
				if open(g) != q {
					t.Fatal("duplicate after restart")
				}
				check("restart", false)
			})
		}
	}
}
