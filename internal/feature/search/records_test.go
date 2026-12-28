package search

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"xggit/internal/cmdkernel"
	"xggit/internal/featuretest"
	"xggit/internal/gitread"
)

func record(text string) Record {
	return Record{Mode: ModeHistory, Worktree: "/repo", Query: gitread.Query{Text: text, Tips: []string{"tip"}}}
}

func texts(list []Record) string {
	var out []string
	for _, r := range list {
		out = append(out, r.Query.Text)
	}
	return strings.Join(out, " ")
}

func TestIdentityIsWhatIsSearchedFor(t *testing.T) {
	r := record("a")
	id := r.Identified().ID
	same := r
	same.ID, same.Starred, same.Used, same.Scope, same.Query.Skip, same.Query.Limit = "x", true, 9, "main", 5, 7
	if got := same.Identified(); len(id) != 24 || got.ID != id || got.Query.Skip != 0 || got.Query.Limit != 0 || !got.Starred || got.Used != 9 || got.Scope != "main" {
		t.Fatalf("%q %+v", id, got)
	}
	for name, change := range map[string]func(*Record){
		"worktree": func(r *Record) { r.Worktree = "/other" }, "revision": func(r *Record) { r.Revision = "x" }, "mode": func(r *Record) { r.Mode = ModeCode },
		"file": func(r *Record) { r.FileHistory = true }, "text": func(r *Record) { r.Query.Text = "b" }, "tips": func(r *Record) { r.Query.Tips = []string{"other"} },
	} {
		other := r
		if change(&other); other.Identified().ID == id {
			t.Error(name, "does not count")
		}
	}
	r.Query.Exact, r.Query.Filters = []string{"one"}, []gitread.HistoryFilter{{Path: "a"}}
	kept := r.Identified()
	r.Query.Tips[0], r.Query.Exact[0], r.Query.Filters[0].Path = "changed", "changed", "changed"
	if kept.Query.Tips[0] != "tip" || kept.Query.Exact[0] != "one" || kept.Query.Filters[0].Path != "a" {
		t.Fatal("shares the query", kept.Query)
	}
	if !(Record{Mode: ModeCode}).Code() || record("a").Code() || record("  ").Worth() || !record("a").Worth() {
		t.Fatal("wrong kind")
	}
}

func TestRemember(t *testing.T) {
	now := time.Unix(100, 0)
	list := Remember(nil, record("first"), now)
	if len(list) != 1 || list[0].ID != record("first").Identified().ID || list[0].Used != 100 {
		t.Fatalf("%+v", list)
	}
	list[0].Starred = true
	for i := range 35 {
		list = Remember(list, record(fmt.Sprint(i)), now)
	}
	if len(list) != 31 || list[0].Query.Text != "34" || list[29].Query.Text != "5" || list[30].Query.Text != "first" {
		t.Fatal(texts(list))
	}
	before := texts(list)
	again := Remember(list, record("first"), time.Unix(200, 0))
	if len(again) != 31 || !again[0].Starred || again[0].Used != 200 || again[0].Query.Text != "first" || texts(list) != before {
		t.Fatal(texts(again))
	}
}

func TestWhere(t *testing.T) {
	en := func(key string) string {
		return map[string]string{"%d 条提交选集": "%d commits", " · %d 个路径/时间条件": " · %d filters"}[key]
	}
	r := record("a")
	r.Scope = "main"
	if got := r.Where(en); got != "main" {
		t.Error(got)
	}
	r.Query.Exact, r.Query.Path, r.Query.Since, r.Query.Filters = []string{"1", "2"}, "src", "2026-01-01", []gitread.HistoryFilter{{}, {}, {}}
	if got := r.Where(en); got != "2 commits · src · 2026-01-01… · 3 filters" {
		t.Error(got)
	}
	r.Query.Since, r.Query.Until = "", "2026-02-01"
	if got := r.Where(en); got != "2 commits · src · …2026-02-01 · 3 filters" {
		t.Error(got)
	}
}

type fakeHost struct {
	pageHost
	list           []Record
	epoch          uint64
	ready, refused error
	writes         int
}

func (h *fakeHost) Ready() error { return h.ready }
func (h *fakeHost) Guard() cmdkernel.Guard {
	return cmdkernel.Guard{Owner: cmdkernel.Owner{RepoIdentity: "repo"}, SourceEpoch: h.epoch + 1}
}
func (h *fakeHost) Records() []Record { return h.list }
func (h *fakeHost) Save(list []Record) (func(), error) {
	h.writes++
	return func() { h.list = list }, h.refused
}

func opened() (*fakeHost, featuretest.Commands[Host]) {
	h := &fakeHost{}
	for _, text := range []string{"c", "b", "a"} {
		h.list = Remember(h.list, record(text), time.Unix(1, 0))
	}
	return h, featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
}

func with(mode, id string) string { return fmt.Sprintf(`{"mode":%q,"target":%q}`, mode, id) }

func TestManagingRecords(t *testing.T) {
	h, c := opened()
	id, before := h.list[1].ID, h.list
	e := c.Run(t, "search.record.manage", with("star", id))
	featuretest.ExpectKinds(t, e, "search.record.applied")
	if !h.list[1].Starred || before[1].Starred || h.list[0].Starred {
		t.Fatal(h.list)
	}
	effect := featuretest.Effects(e)[0]
	if *RecordFact.In(effect.Before) != (Summary{ID: id, Present: true, Count: 3, Key: cmdkernel.Key(before)}) || *RecordFact.In(effect.After) != (Summary{ID: id, Present: true, Starred: true, Count: 3, Key: cmdkernel.Key(h.list)}) {
		t.Fatalf("%+v", effect)
	}
	if effect.After.Owner.RepoIdentity != "repo" || !reflect.DeepEqual(*e.Result.Target, effect.After) {
		t.Fatalf("%+v", e.Result.Target)
	}
	if featuretest.ExpectKinds(t, c.Run(t, "search.record.manage", with("star", id))); h.writes != 1 {
		t.Fatal("wrote nothing new", h.writes)
	}
	e = c.Run(t, "search.record.manage", `{"mode":"clear-recent"}`)
	if after := RecordFact.In(featuretest.Effects(e)[0].After); texts(h.list) != "b" || after.Count != 1 || after.ID != "" || after.Present {
		t.Fatal(texts(h.list), after)
	}
	featuretest.ExpectKinds(t, c.Run(t, "search.record.manage", `{"mode":"clear-recent"}`))
	c.Run(t, "search.record.manage", with("unstar", id))
	if h.list[0].Starred {
		t.Fatal(h.list)
	}
	e = c.Run(t, "search.record.manage", with("delete", id))
	if after := RecordFact.In(featuretest.Effects(e)[0].After); len(h.list) != 0 || after.Present || after.ID != id {
		t.Fatal(h.list, after)
	}
	h, c = opened()
	if c.Run(t, "search.record.manage", with("delete", id)); texts(h.list) != "a c" {
		t.Fatal(texts(h.list))
	}
}

func TestRefusals(t *testing.T) {
	h, c := opened()
	id := h.list[0].ID
	for _, arguments := range []string{with("star", ""), with("delete", ""), with("rename", id), with("clear-recent", id), `{}`} {
		c.Refuses(t, "search.record.manage", arguments, "偏好操作参数无效")
	}
	c.Refuses(t, "search.record.manage", with("star", "gone"), "搜索记录已不存在")
	h.ready = errors.New("not ready")
	c.Refuses(t, "search.record.manage", `{}`, "not ready")
}

func TestAChangeThatCannotBeMade(t *testing.T) {
	for name, c := range map[string]struct {
		between func(*fakeHost)
		reason  string
		writes  int
	}{
		"closed":           {func(h *fakeHost) { h.epoch++ }, "仓库目标已变化，请重新选择", 0},
		"gone":             {func(h *fakeHost) { h.list = nil }, "搜索记录已不存在", 0},
		"only target gone": {func(h *fakeHost) { h.list = h.list[1:] }, "搜索记录已不存在", 0},
		"disk":             {func(h *fakeHost) { h.refused = errors.New("full") }, "保存设置失败：full", 1},
	} {
		h, commands := opened()
		v, err := commands.Prepare("search.record.manage", with("star", h.list[0].ID))
		if err != nil {
			t.Fatal(err)
		}
		e := commands.Start(t, "search.record.manage", v)
		c.between(h)
		if err := v.Apply(h, e); err == nil || err.Error() != c.reason || h.writes != c.writes || len(h.list) > 0 && h.list[0].Starred {
			t.Error(name, err, h.writes)
		}
		featuretest.ExpectKinds(t, e)
	}
	h, commands := opened()
	v, _ := commands.Prepare("search.record.manage", with("star", h.list[0].ID))
	e := commands.Start(t, "search.record.manage", v)
	e.Kernel.EffectContract = &cmdkernel.ResultContract{ID: "other", Effects: []string{"theme.*"}}
	if err := v.Apply(h, e); err == nil || h.writes != 0 {
		t.Fatal("wrote before asking whether it may", err)
	}
}

func TestClearingAsksForNoRecord(t *testing.T) {
	if Asks("target", map[string]string{"mode": "clear-recent"}) || !Asks("target", map[string]string{"mode": "star"}) || !Asks("mode", map[string]string{"mode": "clear-recent"}) {
		t.Fatal("wrong form")
	}
}

func TestTheFirstRecordIsFound(t *testing.T) {
	list := Remember(nil, record("a"), time.Unix(1, 0))
	list[0].Starred = true
	if v := Describe(list, list[0].ID); !v.Present || !v.Starred || v.Count != 1 {
		t.Fatalf("%+v", v)
	}
	if again := Remember(list, record("a"), time.Unix(2, 0)); len(again) != 1 || !again[0].Starred {
		t.Fatalf("%+v", again)
	}
}

// Records written by earlier versions have these names and this ID.
func TestSavedNames(t *testing.T) {
	data, err := json.Marshal([]Record{{Mode: ModeHistory}, {Mode: ModeCode}})
	if err != nil || !strings.Contains(string(data), `"history"`) || !strings.Contains(string(data), `"code"`) {
		t.Fatal(string(data), err)
	}
}

func TestTheIDOfARecordStaysTheSame(t *testing.T) {
	r := Record{Worktree: "/work", Revision: "main", Mode: ModeHistory, FileHistory: true, Scope: "x", Used: 4, Starred: true, Query: gitread.Query{Text: "needle", Tips: []string{"tip"}, Path: "src", Limit: 9}}
	if got := r.Identified().ID; got != "4a5389bd4a4253a161183383" {
		t.Fatal(got)
	}
}

func (h *fakeHost) SavedSearches() RecordStore { return h }
func (*fakeHost) Page() Page                   { panic("record command inspected a result page") }
func (*fakeHost) Actions() PageActions         { panic("record command touched a result page") }
func TestFinishedRecordChangeReleasesTarget(t *testing.T) {
	h, c := opened()
	intent, err := c.Prepare("search.record.manage", with("star", h.list[0].ID))
	if err != nil {
		t.Fatal(err)
	}
	start, err := intent.Start(h)
	if err != nil {
		t.Fatal(err)
	}
	v := intent.(*manage)
	if v.args.Target == "" || reflect.ValueOf(v.target).IsZero() {
		t.Fatal("missing prepared record")
	}
	start.Release()
	if !reflect.ValueOf(v.args).IsZero() || !reflect.ValueOf(v.target).IsZero() {
		t.Fatal("retained an earlier record")
	}
}

func TestRememberAtReplacesOnlyTheSelectedRepository(t *testing.T) {
	old := RememberAt(nil, "one", Record{Worktree: "a", Starred: true}, time.Unix(1, 0))
	next := RememberAt(old, "two", Record{Worktree: "b"}, time.Unix(2, 0))
	last := RememberAt(next, "one", Record{Worktree: "a"}, time.Unix(3, 0))
	if len(old) != 1 || old["one"][0].Used != 1 || len(last) != 2 || last["one"][0].Used != 3 || !last["one"][0].Starred || last["two"][0].Used != 2 {
		t.Fatal(old, next, last)
	}
}

func TestReplayUsesFirstMatchingRecordWithoutKeepingMutableQueryFields(t *testing.T) {
	list := []Record{{ID: "other"}, {ID: "r", Worktree: "a", Query: gitread.Query{Skip: 3, Limit: 9, Tips: []string{"tip"}, Exact: []string{"exact"}}}, {ID: "r", Worktree: "b"}}
	if v, err := ReplayRecord(list, "missing"); v != nil || err == nil || err.Error() != "页面目标已变化，请重新选择" {
		t.Fatal(v, err)
	}
	v, err := ReplayRecord(list, "r")
	if err != nil || v.Worktree != "a" || v.Query.Skip != 0 || v.Query.Limit != 0 {
		t.Fatal(v, err)
	}
	v.Query.Tips[0] = "other"
	v.Query.Exact[0] = "changed"
	if q := list[1].Query; q.Skip != 3 || q.Limit != 9 || q.Tips[0] != "tip" || q.Exact[0] != "exact" {
		t.Fatal(q)
	}
}
