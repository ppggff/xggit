package sidebar

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"xggit/internal/feature"

	"xggit/internal/cmdkernel"
	"xggit/internal/featuretest"
)

type fakeHost struct {
	featuretest.Host
	state   State
	closed  bool
	ready   error
	settled int
	covered bool
	move    Navigate
	expand  Expand
}

func (h *fakeHost) Ready() error { return h.ready }
func (h *fakeHost) Guard() cmdkernel.Guard {
	if h.closed {
		return cmdkernel.Guard{}
	}
	return cmdkernel.Guard{Owner: cmdkernel.Owner{PageID: "page"}, PageIncarnation: 1}
}
func (h *fakeHost) Sidebar() State  { return h.state }
func (h *fakeHost) Install(v State) { h.state = v }
func (h *fakeHost) Settle()         { h.settled++ }

func (h *fakeHost) commands() featuretest.Commands[Host] {
	return featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
}

// configureWith adds the page, which the command always names.
func configureWith(arguments string) string {
	if arguments == `{}` {
		return `{"page":"page"}`
	}
	return `{"page":"page",` + strings.TrimPrefix(arguments, "{")
}

func TestConfiguringTheWholeSidebar(t *testing.T) {
	saved := Saved{Filter: "top", Sort: ByName, Mode: All, Cursor: "row", Collapsed: map[string]bool{"TAGS": true}, FilterCollapsed: map[string]bool{"BRANCHES": true}, GroupSort: map[string]Order{Tags: {Order: ByName}}}
	for arguments, change := range map[string]func(*Saved){
		`{"query":"new"}`:                              func(v *Saved) { v.Filter, v.FilterCollapsed = "new", nil },
		`{"query":""}`:                                 func(v *Saved) { v.Filter, v.FilterCollapsed = "", nil },
		`{"query":"top"}`:                              nil,
		`{"mode":"references"}`:                        func(v *Saved) { v.Mode = References },
		`{"mode":"selected"}`:                          func(v *Saved) { v.Mode = Selected },
		`{"mode":"hidden"}`:                            func(v *Saved) { v.Mode = Hidden },
		`{"mode":"all"}`:                               nil,
		`{"sort":"recent"}`:                            func(v *Saved) { v.Sort = "最近提交" },
		`{"sort":"folders-name"}`:                      func(v *Saved) { v.Sort = "文件夹优先 · 名称" },
		`{"sort":"folders-recent"}`:                    func(v *Saved) { v.Sort = "文件夹优先 · 最近提交" },
		`{"sort":"folders-name","foldersFirst":false}`: nil,
		`{"foldersFirst":true}`:                        func(v *Saved) { v.Sort = "文件夹优先 · 名称" },
		`{"query":"x","mode":"hidden","sort":"recent","foldersFirst":true}`: func(v *Saved) {
			v.Filter, v.FilterCollapsed, v.Mode, v.Sort = "x", nil, Hidden, "文件夹优先 · 最近提交"
		},
	} {
		h := &fakeHost{state: Restore(saved)}
		before := h.state
		e := h.commands().Run(t, "sidebar.configure", configureWith(arguments))
		want := Restore(saved).Save()
		if change == nil {
			if featuretest.ExpectKinds(t, e); h.settled != 0 || !reflect.DeepEqual(h.state.Save(), want) {
				t.Error(arguments, h.state)
			}
			continue
		}
		change(&want)
		featuretest.ExpectKinds(t, e, "sidebar.preferences.applied")
		if got := h.state.Save(); !reflect.DeepEqual(got, want) || h.settled != 1 {
			t.Errorf("%s\ngot  %+v\nwant %+v", arguments, got, want)
			continue
		}
		effect := featuretest.Effects(e)[0]
		if *PreferencesFact.In(effect.Before) != *Describe(before, "") || *PreferencesFact.In(effect.After) != *Describe(h.state, "") || effect.After.Owner.PageID != "page" || !reflect.DeepEqual(*e.Result.Target, effect.After) {
			t.Errorf("%s %+v", arguments, effect)
		}
	}
}

func TestTheOrderAndTheFoldersChangeIndependently(t *testing.T) {
	h := &fakeHost{state: State{}.WithSort("文件夹优先 · 最近提交")}
	h.commands().Run(t, "sidebar.configure", configureWith(`{"sort":"name"}`))
	if h.state.Sort() != "文件夹优先 · 名称" {
		t.Error(h.state.Sort())
	}
	h.commands().Run(t, "sidebar.configure", configureWith(`{"foldersFirst":false}`))
	if h.state.Sort() != "名称" {
		t.Error(h.state.Sort())
	}
}

func TestConfiguringOneGroup(t *testing.T) {
	origin := "REMOTE / origin"
	for _, c := range []struct {
		arguments, group string
		want             Order
	}{
		{`{"group":"branches","sort":"name"}`, Branches, Order{Order: ByName, FoldersFirst: true}},
		{`{"group":"branches","foldersFirst":false,"starredFirst":true}`, Branches, Order{Order: ByCommit, StarredFirst: true}},
		{`{"group":"remote:origin","sort":"recent","foldersFirst":true}`, origin, Order{Order: ByCommit, FoldersFirst: true}},
		{`{"group":"remote:origin","starredFirst":true}`, origin, Order{Order: ByCommit, FoldersFirst: true, StarredFirst: true}},
		{`{"group":"tags","sort":"recent"}`, Tags, Order{Order: ByUpdate, FoldersFirst: true}},
		{`{"group":"tags","starredFirst":true}`, Tags, Order{Order: ByUpdate, FoldersFirst: true, StarredFirst: true}},
		{`{"group":"recent","starredFirst":true}`, Recent, Order{Order: ByVisit, StarredFirst: true}},
		{`{"group":"recent","sort":"type"}`, Recent, Order{Order: ByKind}},
		{`{"group":"favorites","sort":"recent"}`, Favorites, Order{Order: ByVisit}},
		{`{"group":"favorites","sort":"custom","reset":false}`, Favorites, Order{Order: Custom}},
		{`{"group":"worktrees","sort":"current"}`, Worktrees, Order{Order: CurrentFirst}},
		{`{"group":"worktrees","sort":"default"}`, Worktrees, Order{Order: Unsorted}},
		{`{"group":"submodules","sort":"path"}`, Submodules, Order{Order: ByPath}},
	} {
		h := &fakeHost{state: State{}.WithSort("文件夹优先 · 最近提交").WithFilter("x").WithFilterCollapsed(map[string]bool{"a": true})}
		before := h.state
		e := h.commands().Run(t, "sidebar.configure", configureWith(c.arguments))
		featuretest.ExpectKinds(t, e, "sidebar.preferences.applied")
		if !reflect.DeepEqual(h.state.Save(), before.WithOrder(c.group, c.want).Save()) {
			t.Error(c.arguments, h.state.Orders())
		}
		after := PreferencesFact.In(featuretest.Effects(e)[0].After)
		if after.Group != GroupID(c.group) || !after.Override || after.Order != OrderID(c.want.Order) || after.FoldersFirst != c.want.FoldersFirst || after.StarredFirst != c.want.StarredFirst || PreferencesFact.In(featuretest.Effects(e)[0].Before).Override {
			t.Errorf("%s %+v", c.arguments, after)
		}
		e = h.commands().Run(t, "sidebar.configure", configureWith(fmt.Sprintf(`{"group":%q,"reset":true}`, after.Group)))
		featuretest.ExpectKinds(t, e, "sidebar.preferences.applied")
		if _, ok := h.state.Order(c.group); ok {
			t.Error("still has its order", c.group)
		}
	}
	h := &fakeHost{}
	if featuretest.ExpectKinds(t, h.commands().Run(t, "sidebar.configure", configureWith(`{"group":"branches","reset":true}`))); h.state.Orders() != nil || h.settled != 0 {
		t.Error("published that there was nothing to reset")
	}
}

func TestRefusals(t *testing.T) {
	h := &fakeHost{state: State{}.WithSort(ByName)}
	c := h.commands()
	for _, arguments := range []string{
		`{}`, `{"starredFirst":true}`, `{"reset":true}`, `{"mode":"hidden","reset":true}`, `{"mode":"hidden","reset":false}`, `{"mode":"hidden","starredFirst":false}`,
		`{"mode":"x"}`, `{"sort":"x"}`, `{"sort":"type"}`,
		`{"group":"x","sort":"name"}`, `{"group":"remote:","sort":"name"}`, `{"group":"branches"}`, `{"group":"branches","reset":false}`,
		`{"group":"branches","sort":"name","query":"x"}`, `{"group":"branches","sort":"name","mode":"all"}`,
		`{"group":"branches","reset":true,"sort":"name"}`, `{"group":"branches","reset":true,"foldersFirst":true}`, `{"group":"branches","reset":true,"starredFirst":true}`,
		`{"group":"branches","sort":"type"}`, `{"group":"tags","foldersFirst":true}`, `{"group":"recent","foldersFirst":true}`, `{"group":"favorites","starredFirst":true}`, `{"group":"worktrees","starredFirst":false}`,
	} {
		c.Refuses(t, "sidebar.configure", configureWith(arguments), "偏好操作参数无效")
	}
	h.ready = errors.New("not ready")
	c.Refuses(t, "sidebar.configure", configureWith(`{}`), "not ready")
}

func TestThePageCanChangeInBetween(t *testing.T) {
	h := &fakeHost{state: State{}.WithSort(ByName)}
	c := h.commands()
	v, err := c.Prepare("sidebar.configure", configureWith(`{"query":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	e := c.Start(t, "sidebar.configure", v)
	h.state = h.state.WithMode(Hidden).WithCursor("row")
	if err := v.Apply(h, e); err != nil || h.state.Mode() != Hidden || h.state.Cursor() != "row" || h.state.Filter() != "x" {
		t.Fatal(err, h.state)
	}
	v, _ = c.Prepare("sidebar.configure", configureWith(`{"query":"y"}`))
	e = c.Start(t, "sidebar.configure", v)
	h.closed = true
	if err := v.Apply(h, e); err == nil || err.Error() != "仓库目标已变化，请重新选择" || h.state.Filter() != "x" || h.settled != 1 {
		t.Fatal(err, h.state)
	}
}

func TestWhatAGroupFollows(t *testing.T) {
	for _, c := range []struct {
		sort, group string
		want        Order
	}{
		{"", Branches, Order{Order: ByName}}, {"最近提交", Branches, Order{Order: ByCommit}}, {"最近提交", Tags, Order{Order: ByUpdate}}, {"文件夹优先 · 最近提交", "REMOTE / a", Order{Order: ByCommit, FoldersFirst: true}},
		{"最近提交", Favorites, Order{Order: Custom}}, {"文件夹优先 · 名称", Recent, Order{Order: ByVisit}}, {"", Worktrees, Order{Order: Unsorted}}, {"", Submodules, Order{Order: ByPath}},
	} {
		s := State{}.WithSort(c.sort)
		if got := s.Group(c.group); got != c.want {
			t.Error(c, got)
		}
		// An order that the group does not have, as another version may have saved.
		if got := s.WithOrder(c.group, Order{Order: "未来顺序", StarredFirst: true}).Group(c.group); got != c.want {
			t.Error("unknown order", c, got)
		}
	}
	for saved, want := range map[string]string{"": All, "全部": All, "x": All, References: References, Selected: Selected, Hidden: Hidden} {
		if got := (State{}).WithMode(saved).Scope(); got != want {
			t.Error(saved, got)
		}
	}
	for saved, want := range map[string]string{"": "name", "名称": "name", "x": "name", "x 最近提交": "name", "最近提交": "recent", "文件夹优先 · 名称": "folders-name", "文件夹优先 · 最近提交": "folders-recent"} {
		if got := Describe(State{}.WithSort(saved), ""); got.Sort != want || got.Order != strings.TrimPrefix(want, "folders-") {
			t.Error(saved, got)
		}
	}
}

func TestReport(t *testing.T) {
	s := State{}.WithSort(ByName).WithMode(Hidden).WithOrder("REMOTE / old", Order{Order: ByCommit, StarredFirst: true}).WithOrder("unknown", Order{}).WithOrder(Tags, Order{Order: ByUpdate})
	remotes := []string{"remote:origin", "remote:old"}
	v := NewReport(s, remotes)
	var ids []string
	for _, g := range v.Groups {
		ids = append(ids, g.ID)
	}
	if !slices.Equal(ids, []string{"branches", "favorites", "recent", "remote:old", "remote:origin", "submodules", "tags", "worktrees"}) || v.GroupCount != 8 || v.GroupsOmitted != 0 || !slices.Equal(remotes, []string{"remote:origin", "remote:old"}) {
		t.Fatalf("%v %+v", ids, v)
	}
	if v.Order != "name" || v.Sort != "name" || v.Mode != "hidden" || v.FoldersFirst || v.Key != Describe(s, "").Key {
		t.Fatalf("%+v", v)
	}
	if got := v.Groups[3]; !reflect.DeepEqual(got, GroupReport{ID: "remote:old", Order: "recent", Override: true, StarredFirst: true, Orders: []string{"name", "recent"}}) {
		t.Fatalf("%+v", got)
	}
	if got := v.Groups[7]; !reflect.DeepEqual(got, GroupReport{ID: "worktrees", Order: "default", Orders: []string{"default", "name", "path", "current"}}) {
		t.Fatalf("%+v", got)
	}
	for i := range 200 {
		remotes = append(remotes, fmt.Sprintf("remote:%03d", i))
	}
	if v := NewReport(s, remotes); v.GroupCount != 208 || len(v.Groups) != 128 || v.GroupsOmitted != 80 {
		t.Fatal(v.GroupCount, len(v.Groups), v.GroupsOmitted)
	}
}

func TestTheReportDependsOnAllThatIsSaved(t *testing.T) {
	s := State{}.WithSort(ByName)
	key := Describe(s, "").Key
	for name, next := range map[string]State{"filter": s.WithFilter("x"), "sort": s.WithSort(ByCommit), "mode": s.WithMode(Hidden), "order": s.WithOrder(Tags, Order{Order: ByName}), "folders": s.WithFilterCollapsed(map[string]bool{"a": true})} {
		if Describe(next, "").Key == key {
			t.Error(name, "does not count")
		}
	}
	if Describe(s.WithCursor("x").WithCollapsed(map[string]bool{"a": true}), "").Key != key {
		t.Error("reading counts")
	}
	if v := Describe(s.WithFilter("né"), ""); v.FilterBytes != 3 || v.FilterKey != cmdkernel.Key("né") {
		t.Errorf("%+v", v)
	}
}

func TestTheFormAsksForWhatCanBeUsed(t *testing.T) {
	all := []string{"query", "mode", "sort", "group", "foldersFirst", "starredFirst", "reset", "repository"}
	for _, c := range []struct{ group, reset, want string }{
		{"", "", "query mode sort group foldersFirst repository"}, {"x", "", "query mode sort group foldersFirst repository"},
		{"branches", "", "sort group foldersFirst starredFirst reset repository"}, {"remote:a", "false", "sort group foldersFirst starredFirst reset repository"},
		{"tags", "", "sort group starredFirst reset repository"}, {"recent", "", "sort group starredFirst reset repository"}, {"favorites", "", "sort group reset repository"},
		{"branches", "true", "group reset repository"}, {"", "true", "query mode sort group foldersFirst repository"},
	} {
		var got []string
		for _, name := range all {
			if Asks(name, map[string]string{"group": c.group, "reset": c.reset}) {
				got = append(got, name)
			}
		}
		if strings.Join(got, " ") != c.want {
			t.Error(c, got)
		}
	}
	if Asks("page", map[string]string{}) {
		t.Error("asks for the page")
	}
}

func TestMovingTheFoldersKeepsTheOrder(t *testing.T) {
	first := true
	if s, ok := (State{}).WithSort(ByCommit).sorted("", &first); !ok || s.Sort() != foldersFirst+" · "+ByCommit {
		t.Fatal(s.Sort(), ok)
	}
}

func TestModeIDs(t *testing.T) {
	for id, mode := range map[string]string{"all": All, "references": References, "selected": Selected, "hidden": Hidden} {
		if got := (State{}).WithMode(mode).ModeID(); got != id {
			t.Errorf("%s got %q", mode, got)
		}
	}
}

func TestTheReportKeepsOrdersOfRemotesThatAreGone(t *testing.T) {
	v := NewReport(State{}.WithOrder("REMOTE / gone", Order{Order: ByCommit}), nil)
	if !slices.ContainsFunc(v.Groups, func(g GroupReport) bool { return g.ID == "remote:gone" && g.Override }) {
		t.Fatalf("%+v", v.Groups)
	}
}

func TestClosingAGroupOfAnEmptySidebar(t *testing.T) {
	if !(State{}).WithClosed("a", true).Closed("a") || !(State{}).WithGroups([]string{"a"}).Closed("a") {
		t.Fatal("not closed")
	}
}

func TestARemoteWithoutANameHasNoOrders(t *testing.T) {
	for _, g := range NewReport(State{}.WithOrder("REMOTE / ", Order{}), nil).Groups {
		if g.Orders == nil {
			t.Error(g.ID, "would be written as null")
		}
	}
}

func (h *fakeHost) Covered() bool { return h.covered }
func (h *fakeHost) Navigate(move Navigate) (feature.Intent[Host], error) {
	h.move = move
	return nil, errors.New("navigate")
}
func (h *fakeHost) Expand(expand Expand) (feature.Intent[Host], error) {
	h.expand = expand
	return nil, errors.New("expand")
}
