package palette

import (
	"errors"
	"testing"
	"xggit/internal/feature"
)

func TestFormTargetPreservesExplicitPagesAndRejectsAmbiguousPreferences(t *testing.T) {
	h := Owners[int]{Count: 2, At: func(i int) int { return i + 1 }, Matches: func(i int, key string) bool { return key == "both" || key == "two" && i == 2 }}
	p := State{}.WithForm("test", map[string]string{"repository": "both"})
	need := feature.TargetPolicy{WhenPage: feature.ByPageScope}
	if h.Context(p, feature.TargetPolicy{}, nil) != 1 || h.Context(p, need, nil) != 0 || h.Preference(p, false, nil, nil) != 0 {
		t.Fatal("ambiguous alias adopted")
	}
	p = p.WithField("scope", "page")
	if h.Context(p, need, nil) != 0 {
		t.Fatal("invented page")
	}
	p = p.WithField("page", "tab")
	if h.Context(p, need, func(repo, id string) int {
		if repo != "both" || id != "tab" {
			t.Fatal(repo, id)
		}
		return 7
	}) != 7 {
		t.Fatal("lost explicit tab")
	}
	p = p.WithField("repository", "two")
	if h.Context(p, feature.TargetPolicy{Page: feature.NoPageAddress}, func(repo, id string) int { t.Fatal("recent target used stale page"); return 0 }) != 2 {
		t.Fatal("repository-only command lost the named candidate source")
	}
	if h.Preference(p, false, nil, nil) != 2 || h.Preference(p, true, nil, func() int { return 7 }) != 7 || h.Preference(State{}, false, func() int { return 9 }, nil) != 9 {
		t.Fatal("wrong preferences owner")
	}
}
func TestFormAvailabilityChecksTheCapturedLifetimeBeforeReadingReasons(t *testing.T) {
	p := State{}.WithForm("test", map[string]string{"page": "p"}).WithPageTarget(3)
	tr := func(s string) string { return s }
	a := FormAccess[int]{Restarting: func() bool { return false }, Current: func(draft bool) string {
		if draft {
			return "draft"
		}
		return "current"
	}}
	if a.Disabled(p, tr) != "所选命令已不可用" {
		t.Fatal("unknown command")
	}
	a.Known = true
	a.Decode = func() (int, error) { return 0, errors.New("decode") }
	if a.Disabled(p, tr) != "decode" {
		t.Fatal("unparsed command")
	}
	a.Decode = func() (int, error) { return 4, nil }
	a.NeedsPage = func(int) bool { return true }
	a.Page = func(int) (uint64, func() string, error) { return 4, nil, nil }
	if a.Disabled(p, tr) != "原页面已关闭或重建，请重新选择命令目标" {
		t.Fatal("reused a different page")
	}
	a.Page = func(int) (uint64, func() string, error) { return 0, nil, errors.New("page") }
	if a.Disabled(p, tr) != "page" {
		t.Fatal("missing page")
	}
	a.Page = func(int) (uint64, func() string, error) { return 3, func() string { return "ok" }, nil }
	if a.Disabled(p, tr) != "ok" {
		t.Fatal("no page reason")
	}
	a.NeedsPage = func(int) bool { return false }
	a.Repository = func(int) (string, error) { return "", errors.New("repository") }
	if a.Disabled(p, tr) != "repository" {
		t.Fatal("missing repository")
	}
	a.Repository = func(int) (string, error) { return "owner", nil }
	if a.Disabled(p, tr) != "owner" {
		t.Fatal("wrong repository reason")
	}
	a.Foreground = true
	if a.Disabled(p, tr) != "draft" {
		t.Fatal("ignored draft")
	}
	a.PageForm = true
	if a.Disabled(p, tr) != "current" {
		t.Fatal("ignored foreground")
	}
}
