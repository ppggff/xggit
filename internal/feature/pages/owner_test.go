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

func TestCommandTargetResolvesWithoutForegroundFallback(t *testing.T) {
	type repo struct{ page *int }
	page := 1
	first := &repo{&page}
	empty := &repo{}
	current := func(r *repo) *int { return r.page }
	front := func() *repo { return first }
	lookup := func(s string) (*repo, error) {
		switch s {
		case "empty":
			return empty, nil
		case "broken":
			return nil, errors.New("broken")
		}
		return nil, nil
	}
	explicit := func(v cmdexec.Address, accepts func(*int) bool) (*repo, *int, error) {
		if v.Page != "missing" || !accepts(&page) {
			t.Fatal(v)
		}
		return nil, nil, errors.New("closed")
	}
	named := cmdexec.Address{Repository: "empty", Page: "missing"}
	check := func(needs bool, address cmdexec.Address, expected *repo, p *int, message string) {
		t.Helper()
		s, got, err := CommandTarget(needs, address, front, current, lookup, explicit)
		if s != expected || p != got || message == "" && err != nil || message != "" && (err == nil || message != err.Error()) {
			t.Fatal(address, s, got, err)
		}
	}
	check(false, named, first, &page, "")
	check(true, cmdexec.Address{}, first, &page, "")
	check(true, named, nil, nil, "closed")
	check(true, cmdexec.Address{Repository: "empty"}, empty, nil, "")
	check(true, cmdexec.Address{Repository: "broken"}, nil, nil, "broken")
	check(true, cmdexec.Address{Repository: "gone"}, nil, nil, "目标仓库或页面已关闭，请重新选择")
	first = nil
	check(true, cmdexec.Address{}, nil, nil, "")
}
