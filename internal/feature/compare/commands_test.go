package compare

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/gitread"
	"xggit/internal/readtarget"
)

// fakeHost keeps one page. What its commands change is written down in did.
type fakeHost struct {
	featuretest.Host
	page   Page
	epoch  uint64
	front  error
	held   error // the comment that is being written cannot be handed over
	refuse bool
	did    []string
	listed []gitread.Commit
	next   feature.ConfigurationSummary
}

func newHost(p Page) *fakeHost {
	p.Window, p.Kept = true, p.Path
	p.Reading = readtarget.ReadingTarget{Comparison: p.Target, SinglePath: "limited"}
	p.Configured = feature.ConfigurationSummary{Comparison: p.Target, Parent: 1, Order: "topo"}
	return &fakeHost{page: p, listed: []gitread.Commit{commit(oidA, "first"), commit(oidB, "second")}}
}

func (h *fakeHost) note(did string) { h.did = append(h.did, did) }
func (h *fakeHost) Place() (string, cmdkernel.Guard) {
	return "/repo", cmdkernel.Guard{Owner: cmdkernel.Owner{RepoIdentity: "repo", PageID: "page"}, SourceEpoch: h.epoch + 1, PageIncarnation: 1}
}
func (h *fakeHost) Page() Page { return h.page }
func (h *fakeHost) Listed(oid string) gitread.Commit {
	for _, c := range h.listed {
		if c.OID == oid {
			return c
		}
	}
	return gitread.Commit{}
}
func (h *fakeHost) Front(repository, page string) error {
	h.note("front:" + repository + ":" + page)
	return h.front
}
func (h *fakeHost) Settle(leaving bool) error {
	h.note(map[bool]string{true: "leave", false: "settle"}[leaving])
	return h.held
}
func (h *fakeHost) Lifecycle(phase string) feature.LifecycleSummary {
	return feature.LifecycleSummary{Phase: phase, Revision: h.page.Commit.OID, Path: h.page.Path}
}
func (h *fakeHost) Publish(e *cmdexec.Execution, kind string, before, after cmdkernel.Facts, apply func(Display)) bool {
	if h.refuse {
		return false
	}
	_, guard := h.Place()
	return e.Kernel.Commit(guard, []cmdkernel.Effect{{Kind: kind, Before: cmdkernel.Target{Owner: guard.Owner, Facts: before}, After: cmdkernel.Target{Owner: guard.Owner, Facts: after}}}, func() cmdkernel.StateToken {
		apply(h)
		return cmdkernel.StateToken{}
	}) == nil
}
func (h *fakeHost) ShowCommit(c gitread.Commit, v Visit) {
	h.note("show " + c.OID[:1])
	h.page.State, h.page.Commit = h.page.State.WithVisit(v), c
}
func (h *fakeHost) ShowCompared() {
	h.note("compared")
	h.page.State = h.page.State.WithoutVisit()
}
func (h *fakeHost) ShowConfigured(next feature.ConfigurationSummary, swapped bool) {
	h.note(map[bool]string{true: "swap", false: "configure"}[swapped])
	h.next = next
}
func (h *fakeHost) ReadDetails(*cmdexec.Execution) { h.note("read") }

func (h *fakeHost) commands() featuretest.Commands[Host] {
	return featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
}

func TestLookingAtACommitOfAComparison(t *testing.T) {
	h := newHost(fixed())
	h.page.Kept = "kept.txt"
	e := h.commands().Run(t, "comparison.inspect", `{"target":"`+oidA+`","repository":"r","page":"p"}`)
	if want := []string{"front:r:p", "leave", "front::", "show a", "read"}; !slices.Equal(h.did, want) {
		t.Fatal(h.did)
	}
	featuretest.ExpectKinds(t, e, "reading.configuration.applied")
	asked := feature.LifecycleFact.In(e.Kernel.Result.Target)
	if asked.Operation != "comparison.inspect" || asked.Phase != "requested" || asked.Location != "/repo" {
		t.Error(asked)
	}
	effect := featuretest.Effects(e)[0]
	before, after := feature.LifecycleFact.In(effect.Before), feature.LifecycleFact.In(effect.After)
	if before.Phase != "reading" || before.Revision != oidB || before.Path != "b.txt" || after.Phase != "selected" || after.Revision != oidA || after.Path != "" {
		t.Error(before, after)
	}
	visit, ok := h.page.State.Visit()
	if !ok || visit.Target != h.page.Reading || visit.Commit.OID != oidB || visit.Ends[0].OID != oidA || visit.Ends[1].OID != oidB || visit.Path != "kept.txt" || visit.OldPath != "a.txt" {
		t.Error(visit)
	}

	h.did = nil
	if e = h.commands().Run(t, "comparison.inspect", `{"target":"`+oidA+`"}`); len(featuretest.Effects(e)) != 0 || slices.Contains(h.did, "read") {
		t.Error("it is shown already", h.did)
	}
	for name, change := range map[string]func(*Page){"about to change": func(p *Page) { p.Pending = true }, "not read": func(p *Page) { p.Failed = true }, "another": func(p *Page) { p.Commit.OID = oidB }} {
		page := h.page
		change(&h.page)
		h.did = nil
		h.commands().Run(t, "comparison.inspect", `{"target":"`+oidA+`"}`)
		if again, _ := h.page.State.Visit(); !slices.Contains(h.did, "read") || again.Commit.OID != oidB || again.Path != "kept.txt" {
			t.Error(name, h.did, again)
		}
		h.page = page
	}

	h.did = nil
	e = h.commands().Run(t, "comparison.inspect", `{}`)
	after = feature.LifecycleFact.In(featuretest.Effects(e)[0].After)
	if !slices.Equal(h.did, []string{"front::", "leave", "front::", "compared", "read"}) || after.Revision != oidB || after.Path != "kept.txt" {
		t.Error("going back", h.did, after)
	}
}

func TestACommitIsLookedAtOnlyInFront(t *testing.T) {
	target := `{"target":"` + oidA + `"}`
	for reason, change := range map[string]func(*fakeHost){
		"elsewhere":                             func(h *fakeHost) { h.front = errors.New("elsewhere") },
		"比较需要在当前页面查看":                           func(h *fakeHost) { h.page.Covered = true },
		"当前页面没有可查看的比较提交":                        func(h *fakeHost) { h.page.Target.Scope = "staged" },
		"提交不在当前比较列表中":                           func(h *fakeHost) { h.listed = nil },
		"此命令需要应用窗口":                             func(h *fakeHost) { h.page.Window = false },
		"the comment cannot be handed over now": func(h *fakeHost) { h.held = errors.New("the comment cannot be handed over now") },
	} {
		h := newHost(fixed())
		change(h)
		h.commands().Refuses(t, "comparison.inspect", target, reason)
	}
	h := newHost(fixed())
	h.commands().Refuses(t, "comparison.inspect", `{}`, "当前已在比较视图")
	h.page.Restoring = true
	h.commands().Refuses(t, "comparison.inspect", target, "当前页面没有可查看的比较提交")
	history := fixed()
	history.Fixed, history.Pair = false, true
	h = newHost(history)
	h.commands().Refuses(t, "comparison.inspect", target, "当前页面没有可查看的比较提交")
	h.page.State.only = true
	h.commands().Run(t, "comparison.inspect", target)

	for name, change := range map[string]func(*fakeHost){
		"原比较页面已变化":  func(h *fakeHost) { h.epoch++ },
		"原比较页面已变化 ": func(h *fakeHost) { h.front = errors.New("elsewhere") },
		"原比较提交已变化":  func(h *fakeHost) { h.listed = nil },
	} {
		h := newHost(fixed())
		v, err := h.commands().Prepare("comparison.inspect", target)
		if err != nil {
			t.Fatal(err)
		}
		e := h.commands().Start(t, "comparison.inspect", v)
		h.did = nil
		change(h)
		if err := v.Apply(h, e); err == nil || err.Error() != strings.TrimSpace(name) || slices.Contains(h.did, "read") {
			t.Error(name, err, h.did)
		}
	}
	h = newHost(fixed())
	h.refuse = true
	if h.commands().Run(t, "comparison.inspect", target); slices.Contains(h.did, "read") || h.page.State.Visiting() {
		t.Error("nothing is read for a change that was refused", h.did)
	}
}

func TestSwappingTheSides(t *testing.T) {
	h := newHost(fixed())
	e := h.commands().Run(t, "comparison.swap", `{"repository":"r","page":"p"}`)
	if !slices.Equal(h.did, []string{"settle", "swap", "read"}) || h.next.Comparison != (gitread.Comparison{Old: oidB, New: oidA}) || h.next.Order != "topo" {
		t.Fatal(h.did, h.next)
	}
	featuretest.ExpectKinds(t, e, "reading.configuration.applied")
	effect := featuretest.Effects(e)[0]
	if asked := feature.ConfigurationFact.In(e.Kernel.Result.Target); asked == nil || asked.Comparison != h.page.Target {
		t.Error("the command names what it swaps", asked)
	}
	if feature.LifecycleFact.In(e.Kernel.Result.Target).Operation != "comparison.swap" || feature.LifecycleFact.In(effect.Before).Phase != "reading" || feature.LifecycleFact.In(effect.After).Phase != "configured" || feature.ConfigurationFact.In(effect.Before).Comparison != h.page.Target || *feature.ConfigurationFact.In(effect.After) != h.next {
		t.Error(effect)
	}
	for name, c := range map[string]struct {
		change func(*Page)
		reason string
	}{
		"visit":      {func(p *Page) { *p = visiting(*p) }, "请先返回比较"},
		"blocked":    {func(p *Page) { p.Blocked = "blocked" }, "blocked"},
		"scope":      {func(p *Page) { p.Target.Scope = "staged" }, "请选择两个可比较的提交版本"},
		"no old":     {func(p *Page) { p.Target.Old = "" }, "请选择两个可比较的提交版本"},
		"no new":     {func(p *Page) { p.Target.New = "" }, "请选择两个可比较的提交版本"},
		"empty old":  {func(p *Page) { p.Target.Old = empty }, "请选择两个可比较的提交版本"},
		"empty new":  {func(p *Page) { p.Target.New = empty }, "请选择两个可比较的提交版本"},
		"window":     {func(p *Page) { p.Window = false }, "此命令需要应用窗口"},
		"repository": {func(p *Page) { p.Closed = true }, "仓库暂不可用，请重试"},
	} {
		h := newHost(fixed())
		c.change(&h.page)
		h.commands().Refuses(t, "comparison.swap", `{}`, c.reason)
		var rule string
		for _, r := range Feature().Rules {
			if r.ID == AvailableSwap {
				rule = r.Unavailable(h, feature.Question{Command: "comparison.swap"})
			}
		}
		if name != "window" && name != "repository" && rule != c.reason || (name == "window" || name == "repository") && rule != "" {
			t.Error(name, rule)
		}
		if len(h.did) != 0 {
			t.Error(name, h.did)
		}
	}
	named := newHost(fixed())
	named.page.Target.New = "main"
	named.commands().Run(t, "comparison.swap", `{}`)
	for name, change := range map[string]func(*fakeHost){
		"比较目标已变化，请重新选择":  func(h *fakeHost) { h.epoch++ },
		"比较目标已变化，请重新选择 ": func(h *fakeHost) { h.page.Target.IgnoreSpace = true },
		"blocked": func(h *fakeHost) { h.page.Blocked = "blocked" },
	} {
		h := newHost(fixed())
		v, err := h.commands().Prepare("comparison.swap", `{}`)
		if err != nil {
			t.Fatal(err)
		}
		e := h.commands().Start(t, "comparison.swap", v)
		change(h)
		if err := v.Apply(h, e); err == nil || err.Error() != strings.TrimSpace(name) || slices.Contains(h.did, "read") {
			t.Error(name, err, h.did)
		}
	}
	h = newHost(fixed())
	h.held = errors.New("held")
	h.commands().Refuses(t, "comparison.swap", `{}`, "held")
	h.commands().Refuses(t, "comparison.configure", `{"ignoreSpace":true}`, "held")
}

func TestConfiguringWhatIsCompared(t *testing.T) {
	merge := Page{Target: gitread.Comparison{Old: oidB, New: oidA}, EmptyTree: empty, Commit: gitread.Commit{OID: oidA, Parents: []string{oidB, oidC}}, Lists: true}
	working := Page{Working: true, Target: gitread.Comparison{Old: "HEAD", Scope: "staged", IgnoreSpace: true}, EmptyTree: empty}
	stash := Page{Stash: true, Target: gitread.Comparison{Old: oidA, New: oidB, IgnoreSpace: true}, EmptyTree: empty, Commit: merge.Commit,
		Parts: []gitread.Comparison{{Old: oidA, New: oidB}, {Old: oidB, New: oidC}}}
	for _, c := range []struct {
		page      Page
		arguments string
		want      func(*feature.ConfigurationSummary)
	}{
		{working, `{"scope":"all"}`, func(v *feature.ConfigurationSummary) {
			v.Scope, v.Comparison = "all", gitread.Comparison{Scope: "all", IgnoreSpace: true}
		}},
		{working, `{"scope":"untracked","ignoreSpace":false}`, func(v *feature.ConfigurationSummary) {
			v.Scope, v.Comparison = "untracked", gitread.Comparison{Scope: "unstaged"}
		}},
		{working, `{"scope":"conflicts"}`, func(v *feature.ConfigurationSummary) {
			v.Scope, v.Comparison = "conflicts", gitread.Comparison{Scope: "unstaged", IgnoreSpace: true}
		}},
		{stash, `{"part":"staged"}`, func(v *feature.ConfigurationSummary) {
			v.Part, v.Comparison = 1, gitread.Comparison{Old: oidB, New: oidC, IgnoreSpace: true}
		}},
		{stash, `{"part":"all"}`, func(v *feature.ConfigurationSummary) {}},
		{merge, `{"parent":"2"}`, func(v *feature.ConfigurationSummary) {
			v.Parent, v.Comparison = 2, gitread.Comparison{Old: oidC, New: oidA}
		}},
		{merge, `{"ignoreSpace":true}`, func(v *feature.ConfigurationSummary) { v.Comparison.IgnoreSpace = true }},
	} {
		h := newHost(c.page)
		want := h.page.Configured
		c.want(&want)
		e := h.commands().Run(t, "comparison.configure", c.arguments)
		if h.next != want || !slices.Equal(h.did, []string{"settle", "configure", "read"}) {
			t.Error(c.arguments, h.next, h.did)
		}
		effect := featuretest.Effects(e)[0]
		if feature.ConfigurationFact.In(e.Kernel.Result.Target) != nil || feature.LifecycleFact.In(e.Kernel.Result.Target).Operation != "comparison.configure" || *feature.ConfigurationFact.In(effect.Before) != h.page.Configured || *feature.ConfigurationFact.In(effect.After) != want {
			t.Error(c.arguments, effect)
		}
	}
	with := func(p Page, change func(*Page)) Page { change(&p); return p }
	for _, c := range []struct {
		page              Page
		arguments, reason string
	}{
		{with(merge, func(p *Page) { p.Blocked = "blocked" }), `{}`, "blocked"},
		{merge, `{}`, "请至少指定一项比较设置"},
		{merge, `{"scope":"all"}`, "范围只适用于工作区页面"},
		{merge, `{"part":"staged"}`, "当前 Stash 没有此分段"},
		{with(merge, func(p *Page) { p.Parts = stash.Parts }), `{"part":"staged"}`, "当前 Stash 没有此分段"},
		{stash, `{"part":"unstaged"}`, "当前 Stash 没有此分段"},
		{stash, `{"part":"other"}`, "当前 Stash 没有此分段"},
		{stash, `{"parent":"1"}`, "请选择有效的父版本序号"},
		{merge, `{"parent":"0"}`, "请选择有效的父版本序号"},
		{merge, `{"parent":"3"}`, "请选择有效的父版本序号"},
		{merge, `{"parent":"x"}`, "请选择有效的父版本序号"},
		{with(merge, func(p *Page) { p.Pair = true }), `{"parent":"1"}`, "请选择有效的父版本序号"},
		{with(merge, func(p *Page) { p.Fixed = true }), `{"parent":"1"}`, "请选择有效的父版本序号"},
		{with(merge, func(p *Page) { p.Commit.Parents = p.Commit.Parents[:1] }), `{"parent":"1"}`, "请选择有效的父版本序号"},
	} {
		h := newHost(c.page)
		h.commands().Refuses(t, "comparison.configure", c.arguments, c.reason)
		if len(h.did) != 0 {
			t.Error(c.arguments, h.did)
		}
	}
	h := newHost(merge)
	h.page.Closed = true
	h.commands().Refuses(t, "comparison.configure", `{"parent":"1"}`, "仓库暂不可用，请重试")
	h.page.Closed, h.page.Window = false, false
	h.commands().Refuses(t, "comparison.configure", `{"parent":"1"}`, "此命令需要应用窗口")
	visit := newHost(visiting(fixed()))
	visit.page.Commit.Parents = []string{oidB, oidC}
	visit.commands().Run(t, "comparison.configure", `{"parent":"2"}`)
	if visit.next.Parent != 2 || visit.next.Comparison.New != oidA {
		t.Error("a commit of a comparison has its own parents", visit.next)
	}
	refused := newHost(merge)
	refused.refuse = true
	if refused.commands().Run(t, "comparison.configure", `{"parent":"2"}`); slices.Contains(refused.did, "read") {
		t.Error(refused.did)
	}
}

func TestCommandsReadTheirPageAnew(t *testing.T) {
	merge := fixed()
	for id, arguments := range map[string]string{"comparison.inspect": `{"target":"` + oidA + `"}`, "comparison.swap": `{}`, "comparison.configure": `{"ignoreSpace":true}`} {
		v, err := newHost(merge).commands().Prepare(id, arguments)
		if err != nil {
			t.Fatal(id, err)
		}
		if _, ok := v.(feature.PageReader); !ok {
			t.Error(id)
		}
	}
	for _, c := range Feature().Commands {
		d := c.Definition()
		if named := d.ID != "comparison.inspect"; (d.Needs == feature.NeedsPage) != named || d.Async != named || (d.Admission == feature.AdmitForeground) == named || d.State != feature.StateFileReading || d.Result != feature.ResultReading {
			t.Error(d.ID, d.Needs, d.Async, d.Admission)
		}
	}
	for _, p := range Feature().Parts {
		if raw, err := p.Reload([]byte(`{"ComparisonOnly":true,"CompareA":"a"}`)); err != nil || !strings.Contains(string(raw), "Compar") {
			t.Error(p.Record, string(raw), err)
		}
	}
	if !reflect.DeepEqual(Parts, []string{"all", "staged", "unstaged", "untracked"}) {
		t.Error(Parts)
	}
}

// An execution outlives its command. It must not keep what the page listed.
func TestCommandsThatAreOverLetGoOfThePage(t *testing.T) {
	for id, arguments := range map[string]string{"comparison.inspect": `{"target":"` + oidA + `"}`, "comparison.swap": `{}`, "comparison.configure": `{"ignoreSpace":true}`} {
		h := newHost(fixed())
		e := h.commands().Run(t, id, arguments)
		inspected, _ := cmdexec.IntentAs[*inspecting](e)
		configured, _ := cmdexec.IntentAs[*configuring](e)
		if inspected != nil && inspected.chosen.OID != "" || configured != nil && !reflect.DeepEqual(configured.page, Page{}) || inspected == nil && configured == nil {
			t.Error(id, inspected, configured)
		}
	}
}
