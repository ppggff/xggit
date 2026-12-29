package discussion

import (
	"errors"
	"iter"
	"slices"
	"testing"

	"xggit/internal/collaboration"
	"xggit/internal/repocatalog"
)

func TestManagementProjectionPreservesCatalogOrderAndPendingDraft(t *testing.T) {
	makeEntry := func(id, name, path string) repocatalog.Entry {
		return repocatalog.Entry{ID: id, Name: name, DefaultSourceID: "local", Sources: map[string]repocatalog.Source{"local": {Local: &repocatalog.LocalLocation{Path: path}}}}
	}
	catalog := repocatalog.Catalog{Entries: map[string]repocatalog.Entry{
		"b": makeEntry("b", "Repo", "/b"), "a": makeEntry("a", "Repo", "/b"),
		"c": makeEntry("c", "Repo", "/a"), "d": makeEntry("d", "Z", "/z"), "missing": {},
	}}
	w := Workspaces[int, string]{
		Sessions: func() iter.Seq2[int, int] { return slices.All([]int{1, 2}) },
		Space: func(s int) string {
			if s == 1 {
				return "a"
			}
			return "other"
		},
		Pages: func(int) iter.Seq2[int, string] { return slices.All([]string{"p"}) },
		ID:    func(s string) string { return s },
	}
	s := collaboration.NewState()
	d := collaboration.Draft{ID: "d", Space: "a", Page: "p", Title: " stored ", Updated: 3, Anchor: collaboration.Anchor{Path: "a.go", Line: 8, OID: "12345"}}
	s.Drafts[d.ID] = d
	s.Drafts["other"] = collaboration.Draft{ID: "other", Space: "z", Kind: "reply"}
	d.Title, d.Body = " pending ", " body "
	manager := Management{}.WithSpace("a")
	if manager.RepoFilter(nil) != "a" || manager.WithSpace("").RepoFilter(nil) != "" || (Management{}).RepoFilter(func() string { return "active" }) != "active" {
		t.Fatal("wrong space")
	}
	source := ManagementSource{Section: "drafts", Session: 22, Local: Local{}.WithPending(d), Filter: func() string { return manager.RepoFilter(nil) }, Translate: sameText, Short: func(id string) string { return id[:3] }, Origins: func() map[string]string { return w.Origins(func(string) string { return "tab" }) }}
	got := source.Project(manager, s, catalog)
	if got.OwnerKey != "22" || got.RepoFilter != "a" || got.ShowCredential || got.NoDrafts != "当前仓库暂无草稿" || len(got.Drafts) != 1 || s.Drafts["d"].Body != d.Body {
		t.Fatal(got)
	}
	var order []string
	for _, r := range got.Repositories {
		order = append(order, r.ID)
	}
	if !slices.Equal(order, []string{"c", "a", "b", "d"}) {
		t.Fatal(order)
	}
	row := got.Drafts[0]
	if row.Title != "pending" || row.Body != "body" || row.Origin != "tab" || row.Target != "a.go:8 · 123" || row.RepoLocation != "Repo · /b" || row.Version != "3" {
		t.Fatal(row)
	}
	source.Filter = func() string { return "" }
	all := source.Project(manager, s, catalog)
	if all.MenuToken == got.MenuToken || len(all.Drafts) != 2 || all.Drafts[1].RepoName != "z" || all.Drafts[1].Origin != "页面已关闭" || all.Drafts[1].Target != "回复草稿" {
		t.Fatal(all)
	}
	source.Section, source.Origins, source.Filter = "grants", nil, nil
	s.Grants["id"] = collaboration.Grant{ID: "id", Name: "client", Revision: 3, Disabled: true}
	clients := source.Project(manager, s, catalog)
	if !clients.ShowCredential || clients.SelectedClient != "id" || len(clients.Grants) != 1 || !clients.Grants[0].Disabled || clients.Grants[0].Version != "3" {
		t.Fatal(clients)
	}
}
func TestManagementDraftRestoreWaitsAndRechecksSource(t *testing.T) {
	d := collaboration.Draft{Space: "s", ID: "d", Body: "first"}
	manager := Management{}.Waiting("request", d)
	if m, p, e := (Management{}).Settle(nil, nil); m.Opening() != nil || p != nil || e != nil {
		t.Fatal(m, p, e)
	}
	if m, p, e := manager.Settle(func() string { return "grants" }, nil); m.Opening() != nil || p != nil || e != nil {
		t.Fatal(m, p, e)
	}
	for _, status := range []string{"accepted", "pending", "running", "completed", "failed", "missing"} {
		m, p, err := manager.Settle(func() string { return "drafts" }, func(id string) (string, bool, error) {
			if id != "request" {
				t.Fatal(id)
			}
			if status == "failed" {
				return status, true, errors.New("denied")
			}
			return status, status != "missing", nil
		})
		switch status {
		case "accepted", "pending", "running":
			if m.Opening() == nil || p != nil || err != nil {
				t.Fatal(status)
			}
		case "completed":
			if m.Opening() != nil || p == nil || p.Draft != d || err != nil {
				t.Fatal(status)
			}
		default:
			if m.Opening() != nil || p != nil || err == nil || status == "failed" && err.Error() != "denied" {
				t.Fatal(status, err)
			}
		}
	}
	p := manager.Opening()
	if _, err := p.Resume(false, nil, nil, Local{}); err == nil {
		t.Fatal("unavailable")
	}
	if _, err := p.Resume(true, func() string { return "other" }, nil, Local{}); err == nil {
		t.Fatal("wrong source")
	}
	s := collaboration.NewState()
	s.Drafts[d.ID] = d
	active := func() string { return "s" }
	read := func() collaboration.State { return s }
	if got, err := p.Resume(true, active, read, Local{}); err != nil || got != d {
		t.Fatal(got, err)
	}
	d.Body = "changed"
	if _, err := p.Resume(true, active, read, Local{}.WithPending(d)); err == nil {
		t.Fatal("stale draft")
	}
}
func TestManagementDraftLabels(t *testing.T) {
	for kind, want := range map[string]string{"anchor:a": "评论草稿", "reply:2": "回复草稿", "comment:1": "编辑评论", "thread:commit:1": "提交评论", "thread:todo:2": "Todo 评论", "": "Todo 草稿"} {
		if draftLabel(collaboration.Draft{Kind: kind}) != want {
			t.Fatal(kind)
		}
	}
	if draftLabel(collaboration.Draft{Anchor: collaboration.Anchor{Kind: "working"}}) != collaboration.AnchorTag("working") {
		t.Fatal("anchor")
	}
}
