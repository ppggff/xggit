package pages

import (
	"errors"
	"testing"
	"xggit/internal/cmdexec"
)

func TestResolveCurrentIsOnlyForImplicitOwner(t *testing.T) {
	explicit := func(cmdexec.Address, func(int) bool) (int, int, error) { return 4, 5, nil }
	lookup := func(r string) (int, error) {
		if r == "bad" {
			return 0, errors.New("bad")
		}
		return 1, nil
	}
	for _, v := range []struct {
		page, repo string
		allow      bool
		want       int
	}{{"id", "bad", false, 5}, {"", "bad", true, 0}, {"", "", false, 0}, {"", "", true, 2}} {
		r, p, err := ResolveOwner(cmdexec.Address{Page: v.page, Repository: v.repo}, func(int) bool { return v.allow }, explicit, lookup, func(i int) int { return i + 1 })
		if p != v.want || (v.want == 0) != (err != nil) || p != 0 && r != p-1 {
			t.Fatal(v, r, p, err)
		}
	}
}
