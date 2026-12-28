package tag

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/gitread"
	"xggit/internal/pageview"
)

const (
	name  = "refs/tags/v1"
	first = "1111111111111111111111111111111111111111"
	other = "2222222222222222222222222222222222222222"
)

type fakePage struct {
	id      string
	target  Target
	content Content
	closed  bool
}

func (p *fakePage) ID() string { return p.id }
func (p *fakePage) Owner() cmdkernel.Owner {
	return cmdkernel.Owner{RepoIdentity: "repo", PageID: p.id}
}
func (p *fakePage) Target() Target   { return p.target }
func (p *fakePage) Content() Content { return p.content }
func (p *fakePage) Guard() cmdkernel.Guard {
	if p.closed {
		return cmdkernel.Guard{}
	}
	return cmdkernel.Guard{Owner: p.Owner(), SourceEpoch: 1, PageIncarnation: 7}
}

type fakeHost struct {
	source    Source
	sourceErr error
	leaveErr  error
	createErr error
	objects   map[string]string
	open      []*fakePage
	calls     []string
	effects   []cmdkernel.Effect
}

func (h *fakeHost) Closing() bool                    { return false }
func (h *fakeHost) Run() string                      { return "run" }
func (h *fakeHost) Text(key string) string           { return key }
func (h *fakeHost) StateToken() cmdkernel.StateToken { return cmdkernel.StateToken{} }
func (h *fakeHost) Source() (Source, error)          { return h.source, h.sourceErr }
func (h *fakeHost) Object(name string) string        { return h.objects[name] }
func (h *fakeHost) Find(v Target) (Page, bool) {
	for _, p := range h.open {
		if p.target == v {
			return p, true
		}
	}
	return nil, false
}
func (h *fakeHost) Create(v Target) (Page, *gitread.Binding, error) {
	if h.createErr != nil {
		return nil, nil, h.createErr
	}
	return &fakePage{id: "new", target: v}, nil, nil
}
func (h *fakeHost) Leave(Page) error { h.calls = append(h.calls, "leave"); return h.leaveErr }
func (h *fakeHost) Open(_ *cmdexec.Execution, p Page, effects []cmdkernel.Effect) error {
	h.calls, h.effects = append(h.calls, "open "+p.ID()), effects
	return nil
}
func (h *fakeHost) Read(_ *cmdexec.Execution, p Page) { h.calls = append(h.calls, "read "+p.ID()) }
func (h *fakeHost) Remember(p Page)                   { h.calls = append(h.calls, "remember "+p.ID()) }

func newHost() *fakeHost {
	return &fakeHost{objects: map[string]string{name: first},
		source: Source{Location: "/repo", Worktree: "/repo", Front: true, Window: true, Guard: cmdkernel.Guard{Owner: cmdkernel.Owner{RepoIdentity: "repo", PageID: "source"}, SourceEpoch: 1, PageIncarnation: 1}}}
}

func start(t *testing.T, h *fakeHost, args OpenRequest) (*Open, feature.Start) {
	t.Helper()
	v, err := Prepare(h, args)
	if err != nil {
		t.Fatal(err)
	}
	begun, err := v.Start(h)
	if err != nil {
		t.Fatal(err)
	}
	return v, begun
}

func TestOpenRefusesWhatItCannotShow(t *testing.T) {
	for want, change := range map[string]func(*fakeHost, *OpenRequest){
		"lost":           func(h *fakeHost, _ *OpenRequest) { h.sourceErr = errors.New("lost") },
		"工作区已变化，请重新选择":   func(_ *fakeHost, v *OpenRequest) { v.Worktree = "/elsewhere" },
		"标签已不存在，请重新选择":   func(_ *fakeHost, v *OpenRequest) { v.Target = "refs/tags/gone" },
		"引用目标已变化，请重新查询":  func(_ *fakeHost, v *OpenRequest) { v.Revision = other },
		"此命令需要应用窗口":      func(h *fakeHost, _ *OpenRequest) { h.source.Window = false },
		"unsent comment": func(h *fakeHost, _ *OpenRequest) { h.leaveErr = errors.New("unsent comment") },
	} {
		h, args := newHost(), OpenRequest{Target: name, Worktree: "/repo", Revision: first}
		if _, err := Prepare(h, args); err != nil {
			t.Fatal(err)
		}
		change(h, &args)
		if _, err := Prepare(h, args); err == nil || err.Error() != want {
			t.Error(want, err)
		}
	}
	h := newHost()
	h.createErr = errors.New("no source")
	v, err := Prepare(h, OpenRequest{Target: name})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Start(h); !errors.Is(err, h.createErr) {
		t.Fatal(err)
	}
}

func TestOpenAddsAPageAndReadsIt(t *testing.T) {
	for _, target := range []string{name, first} {
		h := newHost()
		v, begun := start(t, h, OpenRequest{Target: target})
		if got := begun.Target; got.Reference != target || got.Revision != first || !reflect.DeepEqual(got.ObjectIDs, []string{first}) || got.DestinationPageID != "new" || got.Owner != h.source.Guard.Owner || ObjectFact.In(got) != nil || begun.Guard.PageIncarnation != 1 {
			t.Fatal(begun)
		}
		if err := v.Apply(h, nil); err != nil {
			t.Fatal(err)
		}
		if strings.Join(h.calls, ",") != "leave,open new,read new" {
			t.Fatal(h.calls)
		}
		if e := h.effects[0]; len(h.effects) != 1 || e.Kind != "tag.page.created" || e.Before.DestinationPageID != "" || e.After.DestinationPageID != "new" {
			t.Fatal(h.effects)
		}
		begun.Release()
		if v.Page() != nil || !reflect.DeepEqual(v.TaskGuard(3), cmdkernel.Guard{}) {
			t.Fatal("a finished command holds its page")
		}
	}
}

func TestOpenShowsAPageThatIsAlreadyOpen(t *testing.T) {
	for _, loaded := range []bool{true, false} {
		for _, front := range []bool{true, false} {
			h := newHost()
			h.source.Front = front
			p := &fakePage{id: "open", target: Target{name, first}}
			if loaded {
				p.content = ContentOf(gitread.TagInfo{OID: first, Target: other, TargetType: "commit", Annotated: true}, name)
			}
			h.open = []*fakePage{{id: "older", target: Target{name, other}}, p}
			v, _ := start(t, h, OpenRequest{Target: name})
			if err := v.Apply(h, nil); err != nil {
				t.Fatal(err)
			}
			want := []string{"open open"}
			kind := "tag.page.reused"
			if front {
				want, kind = append([]string{"leave"}, want...), "tag.page.activated"
			}
			if loaded {
				want = append(want, "remember open")
			}
			if !reflect.DeepEqual(h.calls, want) || h.effects[0].Kind != kind || h.effects[0].Before.DestinationPageID != "open" {
				t.Fatal(loaded, front, h.calls, h.effects)
			}
			if object := ObjectFact.In(h.effects[0].After); loaded != (object != nil) || loaded && (object.OID != first || object.Type != "tag") {
				t.Fatal(object)
			}
		}
	}
}

func TestOpenStopsWhenItsPagesChanged(t *testing.T) {
	for what, change := range map[string]func(*fakeHost, *fakePage){
		"unavailable": func(h *fakeHost, _ *fakePage) { h.sourceErr = errors.New("lost") },
		"moved":       func(h *fakeHost, _ *fakePage) { h.source.Location = "/moved" },
		"replaced":    func(h *fakeHost, _ *fakePage) { h.source.Guard.PageIncarnation++ },
		"closed":      func(_ *fakeHost, p *fakePage) { p.closed = true },
		"renamed":     func(_ *fakeHost, p *fakePage) { p.target.Name = "refs/tags/v2" },
		"other":       func(_ *fakeHost, p *fakePage) { p.target.Object = other },
	} {
		h := newHost()
		p := &fakePage{id: "open", target: Target{name, first}}
		h.open, h.source.Front = []*fakePage{p}, false
		v, _ := start(t, h, OpenRequest{Target: name})
		change(h, p)
		if err := v.Apply(h, nil); err == nil || err.Error() != "标签目标已失效" || len(h.calls) != 0 {
			t.Error(what, err, h.calls)
		}
	}
}

func TestReadBelongsToThePageWhileItShowsTheTarget(t *testing.T) {
	h := newHost()
	v, _ := start(t, h, OpenRequest{Target: name})
	p := v.Page().(*fakePage)
	if g := v.TaskGuard(3); g.Owner.PageID != "new" || g.PageIncarnation != 7 || !reflect.DeepEqual(g.Requests, []cmdkernel.RequestFence{{Lane: "tag-read", Generation: 3}}) {
		t.Fatal(g)
	}
	effect := v.Loaded(ContentOf(gitread.TagInfo{OID: first, Target: first, TargetType: "commit"}, name))
	if effect.Kind != "tag.loaded" || effect.Before.Owner.PageID != "new" || effect.After.Owner.PageID != "new" || ObjectFact.In(effect.Before) != nil || *ObjectFact.In(effect.After) != (Object{OID: first, Type: "commit", Target: first, TargetType: "commit"}) {
		t.Fatal(effect)
	}
	for _, change := range []func(){func() { p.target.Name = "refs/tags/v2" }, func() { p.target.Object = other }, func() { p.closed = true }} {
		p.target, p.closed = Target{name, first}, false
		change()
		if g := v.TaskGuard(3); !reflect.DeepEqual(g, cmdkernel.Guard{}) {
			t.Fatal("a result would still be accepted", g)
		}
	}
}

func TestStateChangesLeaveTheOldValue(t *testing.T) {
	old := State{}.WithName(name).WithReading(pageview.Reading{X: 1, Y: 2})
	moved := old.MovedTo(pageview.Reading{Y: 9})
	if old.Reading() != (pageview.Reading{X: 1, Y: 2}) || old.Moved() != 0 || moved.Moved() != 1 || moved.Name() != name || moved.Reading().Y != 9 {
		t.Fatal(old, moved)
	}
	if old.WithReading(pageview.Reading{X: 5}).Moved() != 0 {
		t.Fatal("reporting a position asked the text to move")
	}
	raw, err := json.Marshal(moved.Save())
	if err != nil || string(raw) != `{"TagY":9}` || Restore(moved.Save()).Reading() != moved.Reading() {
		t.Fatal(string(raw), err)
	}
}

func TestContentBelongsToItsNameAndObject(t *testing.T) {
	c := ContentOf(gitread.TagInfo{OID: strings.Repeat("a", 40), Annotated: true, Target: other, TargetType: "tree"}, name)
	if !c.Shows(Target{name, strings.Repeat("A", 40)}) || c.Shows(Target{name, other}) || c.Shows(Target{"refs/tags/v2", strings.Repeat("a", 40)}) || (Content{}).Shows(Target{}) {
		t.Fatal("content is shown for another target")
	}
	if id, err := c.TagID(); err != nil || id != strings.Repeat("a", 40) {
		t.Fatal(id, err)
	}
	if id, err := c.TargetID(); err != nil || id != other {
		t.Fatal(id, err)
	}
	light := ContentOf(gitread.TagInfo{OID: other, Target: other, TargetType: "blob"}, name)
	if _, err := light.TagID(); err == nil || light.Raw() || light.Object().Type != "blob" {
		t.Fatal("a lightweight tag has no object of its own", err)
	}
	if _, err := (Content{}).TargetID(); err == nil || (Content{}).Object() != nil || (Content{}).Raw() {
		t.Fatal("content that was not read names an object")
	}
	for kind, label := range map[string]string{"blob": "文件内容对象", "tree": "目录树对象", "commit": "提交对象", "": "Git 对象"} {
		raw := ContentOf(gitread.TagInfo{OID: other, Target: other, TargetType: kind}, other)
		if !raw.Raw() || raw.Label() != label {
			t.Fatal(kind, raw.Label())
		}
	}
	if v := Summarize(Target{name, first}, Content{}, "7"); v.Loaded || v.Object != nil || v.Name != name || v.Revision != first || v.RequestID != "7" {
		t.Fatal(v)
	}
}

func TestViewOffersWhatTheObjectHas(t *testing.T) {
	ink := ui.RGB(1, 2, 3)
	frame := Frame{Repository: "repo", Page: "page", Values: pageview.TagValues{Scene: "scene", Error: "failed"}, Text: func(s string) string { return "<" + s + ">" },
		Style: func(icon string) pageview.Control {
			return pageview.Control{IconColor: map[string]ui.Color{"hash": ink}[icon]}
		}}
	model, actions := View(Target{name, first}, Content{}, frame)
	if v := model.Values(); v.Ready || v.Scene != "scene" || v.Error != "failed" || len(actions) != 0 || model.Text("object") != "<标签对象：>" {
		t.Fatal(v, actions)
	}
	c := ContentOf(gitread.TagInfo{OID: first, Target: other, TargetType: "commit", Annotated: true, Tagger: "A <a@example.org> 0 +0000", Message: "text"}, name)
	model, actions = View(Target{name, first}, c, frame)
	v := model.Values()
	if !v.Ready || v.Info.Name != "v1" || v.Info.Raw || !strings.HasPrefix(v.Info.Tagger, "A <a@example.org> · ") || v.Info.Message != "text" || v.CopyObject.IconColor != ink || v.CopyTarget.Label != "<复制目标对象>" || len(actions) != 3 {
		t.Fatal(v, actions)
	}
	for key, want := range map[string]Action{
		v.CopyObject.Key: {"clipboard.copy", json.RawMessage(`{"repository":"repo","page":"page","target":"refs/tags/v1","kind":"tag-object"}`)},
		v.CopyTarget.Key: {"clipboard.copy", json.RawMessage(`{"repository":"repo","page":"page","target":"refs/tags/v1","kind":"tag-target"}`)},
		v.Locate.Key:     {"history.locate", json.RawMessage(`{"repository":"repo","page":"page","target":"` + other + `"}`)},
	} {
		if got := actions[key]; got.Command != want.Command || string(got.Arguments) != string(want.Arguments) {
			t.Fatal(got.Command, string(got.Arguments))
		}
	}
	raw := ContentOf(gitread.TagInfo{OID: first, Target: first, TargetType: "tree"}, first)
	model, actions = View(Target{first, first}, raw, frame)
	if v := model.Values(); !v.Info.Raw || v.Info.Name != "<目录树对象>" || v.CopyTarget.Tooltip != "<复制对象 ID>" || v.Locate.Key != "" || len(actions) != 2 {
		t.Fatal(v, actions)
	}
	if model, _ := View(Target{name, other}, c, frame); model.Values().Ready {
		t.Fatal("showed the content of another object")
	}
}

func TestTaggerLabelKeepsWhatItCannotRead(t *testing.T) {
	for _, raw := range []string{"", "A <a@example.org>", "A <a@example.org> 1", "A <a@example.org> x +0000"} {
		if taggerLabel(raw) != raw {
			t.Fatal(raw, taggerLabel(raw))
		}
	}
}

func TestCopyIDDistinguishesAnnotatedObjectAndTarget(t *testing.T) {
	c := ContentOf(gitread.TagInfo{OID: first, Target: other, Annotated: true}, name)
	for object, want := range map[bool]string{true: first, false: other} {
		n, id, err := CopyID(c, object)
		if n != name || id != want || err != nil {
			t.Fatal(n, id, err)
		}
	}
	if _, _, err := CopyID(Content{}, false); err == nil {
		t.Fatal("unloaded tag")
	}
}
