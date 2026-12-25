package favorites

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
)

// fakeHost keeps the favorites of one repository.
type fakeHost struct {
	featuretest.Host
	list, sorted []bookmark.Bookmark
	visible      []int
	epoch        uint64
	ready        error
	refused      error // by the disk
	unsettled    error
	saved        []Change
	settled      int
}

var shownFact = cmdkernel.NewFact[struct {
	Order string `json:"order"`
}](9000, "shown")

func shown(order string) cmdkernel.FactValue {
	return shownFact.Of(&struct {
		Order string `json:"order"`
	}{order})
}

func (h *fakeHost) Ready() error { return h.ready }
func (h *fakeHost) Guard() cmdkernel.Guard {
	return cmdkernel.Guard{Owner: cmdkernel.Owner{RepoIdentity: "repo"}, SourceEpoch: h.epoch + 1}
}
func (h *fakeHost) Favorites() []bookmark.Bookmark { return h.list }
func (h *fakeHost) Label(target string) string     { return "label of " + target }
func (h *fakeHost) Listed() Listing {
	v := Listing{Items: h.sorted, Visible: h.visible, Before: shown("before"), After: shown("after")}
	if v.Items == nil {
		v.Items = h.list
	}
	if v.Visible == nil {
		for i := range v.Items {
			v.Visible = append(v.Visible, i)
		}
	}
	return v
}

func (h *fakeHost) Save(_ *cmdexec.Execution, c Change) (func(), error) {
	if h.refused != nil {
		return nil, h.refused
	}
	h.saved = append(h.saved, c)
	return func() { h.list = c.List }, nil
}

func (h *fakeHost) Settle() error {
	h.settled++
	return h.unsettled
}

func commands(h *fakeHost) featuretest.Commands[Host] {
	return featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
}

func named(targets ...string) []bookmark.Bookmark {
	var out []bookmark.Bookmark
	for _, v := range targets {
		out = append(out, bookmark.Bookmark{Kind: "commit", Target: v, Label: "name " + v})
	}
	return out
}

func targets(list []bookmark.Bookmark) string {
	var out []string
	for _, v := range list {
		out = append(out, v.Target)
	}
	return strings.Join(out, " ")
}

func TestSettingAFavorite(t *testing.T) {
	h := &fakeHost{list: named("a", "b")}
	c := commands(h)
	before := h.list
	e := c.Run(t, "favorite.set", `{"kind":"file","target":"HEAD","path":"x.go","name":"X","enabled":true}`)
	added := bookmark.Bookmark{Kind: "file", Target: "HEAD", Path: "x.go", Label: "X"}
	featuretest.ExpectKinds(t, e, "favorite.applied")
	if targets(h.list) != "a b HEAD" || h.list[2] != added || targets(before) != "a b" || h.settled != 1 {
		t.Fatal(h.list, before, h.settled)
	}
	if got := h.saved[0]; got.Arranged || *got.Undo != (Undo{Bookmark: added, Index: 2}) {
		t.Fatalf("%+v", got.Undo)
	}
	effect := featuretest.Effects(e)[0]
	was, is := FavoriteFact.In(effect.Before), FavoriteFact.In(effect.After)
	if *was != (Summary{Kind: "file", Target: "HEAD", Path: "x.go", Index: -1, Count: 2, Key: cmdkernel.Key(before)}) || *is != (Summary{Kind: "file", Target: "HEAD", Path: "x.go", Present: true, Index: 2, Count: 3, Key: cmdkernel.Key(h.list)}) {
		t.Fatalf("%+v %+v", was, is)
	}
	if effect.After.Owner.RepoIdentity != "repo" || cmdkernel.Key(*e.Result.Target) != cmdkernel.Key(effect.After) {
		t.Fatalf("%+v", e.Result.Target)
	}

	// The same object under another path is another favorite, and a new name
	// does not replace the old one.
	c.Run(t, "favorite.set", `{"kind":"file","target":"HEAD","path":"y.go","enabled":true}`)
	if h.list[3].Label != "label of HEAD" {
		t.Fatal(h.list)
	}
	e = c.Run(t, "favorite.set", `{"kind":"commit","target":"a","name":"other","enabled":true}`)
	if featuretest.ExpectKinds(t, e); len(h.saved) != 2 || h.settled != 2 || h.list[0].Label != "name a" {
		t.Fatal(h.saved, h.list)
	}

	c.Run(t, "favorite.set", `{"kind":"commit","target":"a","enabled":false}`)
	if targets(h.list) != "b HEAD HEAD" || *h.saved[2].Undo != (Undo{Bookmark: named("a")[0], Present: true}) {
		t.Fatal(h.list, h.saved[2].Undo)
	}
	featuretest.ExpectKinds(t, c.Run(t, "favorite.set", `{"kind":"commit","target":"a","enabled":false}`))
	h.list = nil
	featuretest.ExpectKinds(t, c.Run(t, "favorite.set", `{"kind":"commit","target":"a","enabled":false}`))
	if len(h.saved) != 3 {
		t.Fatal(h.saved)
	}
}

func TestSettingIsNamedAfterWhatItDoes(t *testing.T) {
	h := &fakeHost{list: named("a", "b")}
	for arguments, want := range map[string]string{
		`{"kind":"commit","target":"a","enabled":true}`:  "favorite-add",
		`{"kind":"commit","target":"a","enabled":false}`: "favorite-remove",
	} {
		v, err := commands(h).Prepare("favorite.set", arguments)
		if err != nil || v.(feature.Described).Action() != want {
			t.Error(arguments, v, err)
		}
	}
	v, err := commands(h).Prepare("favorite.move", `{"kind":"commit","target":"a","direction":"down"}`)
	if err != nil || v.(feature.Described).Action() != "" {
		t.Error(v, err)
	}
}

func TestMovingAFavorite(t *testing.T) {
	for _, c := range []struct {
		visible                 []int
		target, direction, want string
	}{
		{nil, "c", "up", "a c b d"}, {nil, "b", "down", "a c b d"}, {nil, "c", "first", "c a b d"}, {nil, "b", "last", "a c d b"},
		{nil, "a", "up", ""}, {nil, "a", "first", ""}, {nil, "d", "down", ""}, {nil, "d", "last", ""},
		{[]int{0, 2, 3}, "d", "first", "d b a c"}, {[]int{0, 2, 3}, "a", "last", "c b d a"}, {[]int{1}, "b", "up", ""},
	} {
		h := &fakeHost{list: named("a", "b", "c", "d"), visible: c.visible}
		before := h.list
		e := commands(h).Run(t, "favorite.move", fmt.Sprintf(`{"kind":"commit","target":%q,"direction":%q}`, c.target, c.direction))
		if targets(before) != "a b c d" {
			t.Fatal("changed the old list")
		}
		if c.want == "" {
			if featuretest.ExpectKinds(t, e); len(h.saved) != 0 {
				t.Error(c, h.saved)
			}
			continue
		}
		featuretest.ExpectKinds(t, e, "favorite.applied")
		if targets(h.list) != c.want || !h.saved[0].Arranged || h.saved[0].Undo != nil || h.settled != 1 {
			t.Error(c, targets(h.list), h.saved)
			continue
		}
		effect := featuretest.Effects(e)[0]
		if shownFact.In(effect.Before).Order != "before" || shownFact.In(effect.After).Order != "after" || FavoriteFact.In(effect.Before).Index != bookmark.Index(before, named(c.target)[0]) || FavoriteFact.In(effect.After).Index != bookmark.Index(h.list, named(c.target)[0]) {
			t.Errorf("%v %+v", c, effect)
		}
	}
}

func TestMovingStartsFromTheOrderThatIsShown(t *testing.T) {
	h := &fakeHost{list: named("a", "b", "c"), sorted: named("c", "a", "b")}
	commands(h).Run(t, "favorite.move", `{"kind":"commit","target":"b","direction":"up"}`)
	if targets(h.list) != "c b a" {
		t.Fatal(targets(h.list))
	}
	h = &fakeHost{list: named("a", "b"), sorted: named("b", "a")}
	featuretest.ExpectKinds(t, commands(h).Run(t, "favorite.move", `{"kind":"commit","target":"a","direction":"first"}`), "favorite.applied")
	if targets(h.list) != "a b" || !h.saved[0].Arranged {
		t.Fatal("kept showing another order", h.saved)
	}
}

func TestRefusals(t *testing.T) {
	h := &fakeHost{list: named("a", "b"), visible: []int{0}}
	c := commands(h)
	for _, arguments := range []string{`{"kind":"tree","target":"a","enabled":true}`, `{"kind":"commit","target":"","enabled":true}`, `{"kind":"commit","target":"a"}`} {
		c.Refuses(t, "favorite.set", arguments, "偏好操作参数无效")
	}
	for _, arguments := range []string{`{"kind":"tree","target":"a","direction":"up"}`, `{"kind":"commit","target":"a","direction":"left"}`, `{"kind":"commit","target":"z","direction":"up"}`} {
		c.Refuses(t, "favorite.move", arguments, "偏好操作参数无效")
	}
	c.Refuses(t, "favorite.move", `{"kind":"commit","target":"b","direction":"up"}`, "收藏不在当前侧栏范围内")
	h.ready = errors.New("not ready")
	c.Refuses(t, "favorite.set", `{"kind":"tree"}`, "not ready")
	c.Refuses(t, "favorite.move", `{"kind":"tree"}`, "not ready")
}

func apply(t *testing.T, h *fakeHost, between func()) (*cmdexec.Execution, error) {
	t.Helper()
	c := commands(h)
	v, err := c.Prepare("favorite.set", `{"kind":"commit","target":"new","enabled":true}`)
	if err != nil {
		t.Fatal(err)
	}
	e := c.Start(t, "favorite.set", v)
	between()
	err = v.Apply(h, e)
	e.Kernel.FinishBody(err)
	return e, err
}

func TestAChangeThatCannotBeMade(t *testing.T) {
	h := &fakeHost{list: named("a")}
	if e, err := apply(t, h, func() { h.epoch++ }); err == nil || err.Error() != "仓库目标已变化，请重新选择" || len(h.saved) != 0 || len(featuretest.Effects(e)) != 0 {
		t.Fatal(err, h.saved)
	}
	h.refused = errors.New("disk full")
	if e, err := apply(t, h, func() {}); err == nil || err.Error() != "保存设置失败：disk full" || len(h.list) != 1 || h.settled != 0 || len(featuretest.Effects(e)) != 0 {
		t.Fatal(err, h.list)
	}
	h.refused, h.unsettled = nil, errors.New("session")
	if e, err := apply(t, h, func() {}); err == nil || err.Error() != "收藏已应用，保存配对会话失败：session" || len(h.list) != 2 || len(featuretest.Effects(e)) != 1 {
		t.Fatal(err, h.list)
	}
	other := cmdkernel.ResultContract{ID: "other", Effects: []string{"theme.*"}}
	h = &fakeHost{}
	c := commands(h)
	v, _ := c.Prepare("favorite.set", `{"kind":"commit","target":"new","enabled":true}`)
	e := c.Start(t, "favorite.set", v)
	e.Kernel.EffectContract = &other
	if err := v.Apply(h, e); err == nil || len(h.saved) != 0 {
		t.Fatal("wrote before asking whether it may", err)
	}
}

func TestAChangeStartsFromWhatIsThereThen(t *testing.T) {
	h := &fakeHost{list: named("a")}
	if _, err := apply(t, h, func() { h.list = named("b", "c") }); err != nil || targets(h.list) != "b c new" {
		t.Fatal(err, h.list)
	}
}

func TestReport(t *testing.T) {
	if v := NewReport(nil); v.Count != 0 || v.Items == nil || v.Omitted != 0 || v.Key != cmdkernel.Key([]bookmark.Bookmark(nil)) {
		t.Fatalf("%+v", v)
	}
	list := []bookmark.Bookmark{{Kind: "file", Target: "HEAD", Path: "a", Label: "A"}}
	if v := NewReport(list); v.Items[0] != (Item{Kind: "file", Target: "HEAD", Path: "a", Name: "A"}) || v.Key != cmdkernel.Key(list) {
		t.Fatalf("%+v", v)
	}
	for i := range 200 {
		list = append(list, bookmark.Bookmark{Kind: "commit", Target: fmt.Sprint(i)})
	}
	if v := NewReport(list); v.Count != 201 || len(v.Items) != 128 || v.Omitted != 73 || v.Items[127].Index != 127 || v.Items[127].Target != "126" {
		t.Fatalf("%+v", v)
	}
}

func TestOnlyFilesHaveAPath(t *testing.T) {
	for kind, want := range map[string]bool{"file": true, "blame": true, "commit": false, "": false} {
		if values := map[string]string{"kind": kind}; Asks("path", values) != want || !Asks("target", values) {
			t.Error(kind)
		}
	}
}

func TestTheFirstFavoriteIsPresent(t *testing.T) {
	list := named("a", "b")
	if v := Describe(list, list[0]); !v.Present || v.Index != 0 {
		t.Fatalf("%+v", v)
	}
}
