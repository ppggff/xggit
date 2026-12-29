package app

import (
	"fmt"
	"testing"
	"xggit/internal/repocatalog"
	"xggit/internal/workspacenav"

	"github.com/egoist/mygo/ui"
)

// Exercise live headers with both overlapping and unique repository names.
func shellBenchCatalog(t testing.TB, n int) *repocatalog.Store {
	t.Helper()
	store, err := repocatalog.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(store.Close)
	if err := store.Update(store.Revision(), nil, func(c *repocatalog.Catalog) error {
		if err := c.SetApplicationGit("git"); err != nil {
			return err
		}
		for i := range n {
			location := fmt.Sprintf("/work/%d/name-%d", i, i%17)
			_, err := c.RegisterObserved(repocatalog.Source{Kind: repocatalog.LocalGit, Local: &repocatalog.LocalLocation{Path: location}, ExecutionID: repocatalog.LocalDefaultExecution, TargetObserved: true, CanonicalIdentity: location + "/.git"}, []string{location})
			if err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return store
}
func BenchmarkShellFrameProjection(b *testing.B) {
	for _, size := range []int{0, 60} {
		b.Run(fmt.Sprint(size), func(b *testing.B) {
			a := navFixture()
			a.refreshTheme()
			if size > 0 {
				useCatalog(a, shellBenchCatalog(b, size))
				tabs := []*session{a.current()}
				for i := range 7 {
					other := navFixture().current()
					other.repo.Path = fmt.Sprintf("/other/%d/repo", i)
					tabs = append(tabs, other)
				}
				a.sessions = workspacenav.Of(tabs...)
			}
			ran := false
			_ = ui.NewTester(func(c *ui.Context) {
				if ran {
					return
				}
				ran = true
				if f := a.projectShellHeader(c, 1280); len(f.model.OpenMenu()) != size+1 {
					b.Fatal("missing repository choices")
				}
				b.ReportAllocs()
				for b.Loop() {
					_ = a.projectShellHeader(c, 1280)
					_ = a.projectShellStatus(c)
					_ = a.projectShellLayout(c)
				}
			}, 1280, 800)
			if !ran {
				b.Fatal("missing frame")
			}
		})
	}
}
