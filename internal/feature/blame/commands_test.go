package blame

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/featuretest"
	"xggit/internal/gitread"
	"xggit/internal/stdwidgets"
	"xggit/internal/tablecolumns"
)

var (
	oidA, oidB = strings.Repeat("a", 40), strings.Repeat("b", 40)
	notYet     = strings.Repeat("0", 40)
)

// fakeHost keeps one page with five lines, the second of which is selected.
type fakeHost struct {
	featuretest.Host
	page       Page
	columns    tablecolumns.Columns
	epoch      uint64
	stopped    int
	unsaved    error
	noFile     bool
	saved      int
	refusals   int // commits that are refused from now on, counted down
	refuseFrom int
}

func newHost() *fakeHost {
	lines := []gitread.BlameLine{{Line: 1, OID: oidA, Author: "Ann", Email: "ann@x"}, {Line: 2, OID: oidA, Author: "Ann", Email: "ann@x"}, {Line: 3, OID: oidB, Author: "Bob"}, {Line: 4, OID: notYet}, {Line: 5, OID: oidA, Author: "Ann", Email: "ann@x"}}
	state := New().WithContent(Target{Row: 1}, ContentOf("a.txt", lines)).WithPosition(stdwidgets.ListPosition{Row: 1, Offset: 2})
	return &fakeHost{page: Page{Open: true, Window: true, Revision: "rev", Path: "a.txt", Read: 7, Lines: "lines", Selection: "selection", State: state}}
}

func (h *fakeHost) Page() Page       { return h.page }
func (h *fakeHost) SetState(v State) { h.page.State = v }
func (h *fakeHost) StopOpening()     { h.stopped++ }
func (h *fakeHost) Place() (string, cmdkernel.Guard) {
	return "/repo", cmdkernel.Guard{Owner: cmdkernel.Owner{RepoIdentity: "repo", PageID: "page"}, SourceEpoch: h.epoch + 1, PageIncarnation: 1}
}
func (h *fakeHost) Columns() tablecolumns.Columns     { return h.columns }
func (h *fakeHost) SetColumns(v tablecolumns.Columns) { h.columns = v }
func (h *fakeHost) SaveColumns(*cmdexec.Execution) (bool, error) {
	h.saved++
	return !h.noFile, h.unsaved
}
func (h *fakeHost) Commit(e *cmdexec.Execution, effects []cmdkernel.Effect, apply func()) error {
	if h.refuseFrom++; h.refusals != 0 && h.refuseFrom >= h.refusals {
		return errors.New("refused")
	}
	_, guard := h.Place()
	return e.Kernel.Commit(guard, effects, func() cmdkernel.StateToken { apply(); return cmdkernel.StateToken{} })
}

func commands(h *fakeHost) featuretest.Commands[Host] {
	return featuretest.Commands[Host]{Feature: Feature(), Host: h, Base: &h.Host}
}

func locate(h *fakeHost, arguments string) (feature.Locate, error) {
	for _, c := range Feature().Commands {
		if c.Definition().ID == "blame.open" {
			v, err := c.Prepare(h, []byte(arguments))
			if err != nil {
				return feature.Locate{}, err
			}
			return *v.Locate, nil
		}
	}
	panic("no blame.open")
}

func TestSelectingALineTellsWhatChanged(t *testing.T) {
	h := newHost()
	e := commands(h).Run(t, "blame.select", `{"line":"3","target":"`+oidB+`","projectionToken":"lines","selectionToken":"selection"}`)
	featuretest.ExpectKinds(t, e, "blame.selection.applied")
	effect := featuretest.Effects(e)[0]
	before, after := feature.SelectionFact.In(effect.Before), feature.SelectionFact.In(effect.After)
	want := feature.SelectionSummary{Kind: "blame", Revision: "rev", Path: "a.txt", Line: 3, Commit: oidB, Index: 3, Count: 5, SelectedCount: 1}
	if *after != want || before.Line != 2 || before.Commit != oidA || effect.Before.Owner.PageID != "page" || effect.After.Owner.PageID != "page" {
		t.Error(before, after, effect)
	}
	asked := feature.LifecycleFact.In(e.Kernel.Result.Target)
	if asked == nil || asked.Operation != "blame.select" || asked.Phase != "requested" || asked.Location != "/repo" || feature.SelectionFact.In(e.Kernel.Result.Target).Line != 3 {
		t.Error("the start says something else", asked)
	}
	if h.page.State.Row() != 2 || h.page.State.Delivery().Row != 2 || h.stopped != 1 {
		t.Error(h.page.State.Row(), h.page.State.Delivery(), h.stopped)
	}
}

func TestSelectingWithoutScrolling(t *testing.T) {
	h := newHost()
	version := h.page.State.Version()
	commands(h).Run(t, "blame.select", `{"line":"5","reveal":false}`)
	if s := h.page.State; s.Row() != 4 || s.Version() != version || s.Position().Row != 1 {
		t.Error("the list was scrolled", s.Row(), s.Version(), s.Position())
	}
	e := commands(h).Run(t, "blame.select", `{"line":"5","reveal":false}`)
	if featuretest.ExpectKinds(t, e); h.stopped != 1 {
		t.Error("selecting the same line stops what it opens")
	}
	e = commands(h).Run(t, "blame.select", `{"line":"5"}`)
	if featuretest.ExpectKinds(t, e, "reading.navigation.requested"); h.page.State.Delivery().Row != 4 || h.stopped != 1 {
		t.Error("the selected line is not shown", h.page.State.Delivery())
	}
}

func TestMovingTheSelection(t *testing.T) {
	for _, c := range []struct {
		direction string
		row, want int
	}{
		{"next", 0, 1}, {"next", 1, 2}, {"next", 4, 4}, {"previous", 1, 0}, {"previous", 0, 0}, {"first", 3, 0}, {"last", 1, 4},
		{"next-commit", 1, 2}, {"next-commit", 4, 4}, {"previous-commit", 2, 0}, {"previous-commit", 0, 0},
		{"previous", -1, 0}, {"next", -1, 0}, {"first", -1, 0}, {"last", -1, 4},
		{"previous-commit", -1, 0}, {"next-commit", -1, 0}, {"last", 4, 4}, {"first", 0, 0},
	} {
		h := newHost()
		h.page.State = h.page.State.WithRow(c.row)
		e := commands(h).Run(t, "blame.move", `{"direction":"`+c.direction+`"}`)
		if asked := feature.LifecycleFact.In(e.Kernel.Result.Target); asked.Operation != "blame.move" {
			t.Error(asked)
		}
		if h.page.State.Row() != c.want || h.page.State.Delivery().Row != c.want {
			t.Error(c, h.page.State.Row(), h.page.State.Delivery())
		}
	}
}

func TestTheFirstLineIsDescribed(t *testing.T) {
	h := newHost()
	e := commands(h).Run(t, "blame.select", `{"line":"1"}`)
	if after := feature.SelectionFact.In(featuretest.Effects(e)[0].After); after.Line != 1 || after.Index != 1 || after.SelectedCount != 1 {
		t.Error(after)
	}
	h.page.State = h.page.State.WithRow(5) // no line has it
	if _, ok := h.page.State.Selected(); ok || summary(h.page, 5).SelectedCount != 0 {
		t.Error("a line after the last one")
	}
}

func TestSelectionIsRefusedBeforeItStarts(t *testing.T) {
	h := newHost()
	for arguments, reason := range map[string]string{
		`{"line":""}`:                            "", // the selected one
		`{"line":"x"}`:                           "请输入有效的行号",
		`{"line":"0"}`:                           "请输入有效的行号",
		`{"line":"6"}`:                           "该行号不在当前 Blame 中",
		`{"line":"1","target":"` + oidB + `"}`:   "Blame 行的提交已变化",
		`{"line":"1","projectionToken":"older"}`: "结果列表已变化",
		`{"line":"1","selectionToken":"older"}`:  "结果选择已变化",
	} {
		if reason != "" {
			commands(h).Refuses(t, "blame.select", arguments, reason)
		} else if _, err := commands(h).Prepare("blame.select", arguments); err != nil {
			t.Error(arguments, err)
		}
	}
	commands(h).Refuses(t, "blame.move", `{"direction":"next","projectionToken":"older"}`, "结果列表已变化")
	commands(h).Refuses(t, "blame.move", `{"direction":"next","selectionToken":"older"}`, "结果选择已变化")
	h.page.State = h.page.State.WithRow(-1)
	commands(h).Refuses(t, "blame.select", `{"line":""}`, "请先选择 Blame 行")
	for reason, change := range map[string]func(*Page){
		"仓库暂不可用":           func(p *Page) { p.Unavailable = true },
		"请等待读取完成":          func(p *Page) { p.Reading = true },
		"请先打开 Blame 页面":    func(p *Page) { p.Open = false },
		"当前 Blame 没有可操作的行": func(p *Page) { p.State = New() },
	} {
		h := newHost()
		change(&h.page)
		commands(h).Refuses(t, "blame.select", `{"line":"1"}`, reason)
		commands(h).Refuses(t, "blame.move", `{"direction":"next"}`, reason)
	}
}

// What a command was prepared for may be gone when it is carried out.
func TestSelectionChangesNothingOnceThePageHasMovedOn(t *testing.T) {
	for name, change := range map[string]func(*fakeHost){
		"page":      func(h *fakeHost) { h.epoch++ },
		"lines":     func(h *fakeHost) { h.page.Lines = "newer" },
		"selection": func(h *fakeHost) { h.page.Selection = "newer" },
		"commit":    func(h *fakeHost) { h.refusals = 1 },
	} {
		h := newHost()
		c := commands(h)
		v, err := c.Prepare("blame.select", `{"line":"3"}`)
		if err != nil {
			t.Fatal(err)
		}
		e := c.Start(t, "blame.select", v)
		change(h)
		if err := v.Apply(h, e); err == nil || h.page.State.Row() != 1 {
			t.Error(name, err, h.page.State.Row())
		}
		if name != "commit" && h.stopped != 0 {
			t.Error("stopped what the page opens:", name)
		}
	}
}

func TestOpeningTheCommitOfALine(t *testing.T) {
	h := newHost()
	v, err := locate(h, `{"line":"3","target":"`+oidB+`"}`)
	if err != nil {
		t.Fatal(err)
	}
	owner := cmdkernel.Owner{RepoIdentity: "repo", PageID: "page"}
	want := cmdkernel.Target{Owner: owner, Path: "a.txt", Revision: "rev", Line: 3, ObjectIDs: []string{oidB}}
	before := want.Clone()
	before.Line, before.ObjectIDs = 2, []string{oidA}
	if v.Commit != oidB || !reflect.DeepEqual(v.Target, want) || !reflect.DeepEqual(v.Effects, []cmdkernel.Effect{{Kind: "blame.line.selected", Before: before, After: want}}) {
		t.Errorf("%+v", v)
	}
	if h.page.State.Row() != 1 || !v.Live() {
		t.Error("preparing it changed the page")
	}
	h.page.State = h.page.State.WithPosition(stdwidgets.ListPosition{Row: 3})
	if v.Install(); h.page.State.Row() != 2 || h.page.State.Position().Row != 3 {
		t.Error("the line is not selected, or the list was scrolled back", h.page.State.Row(), h.page.State.Position())
	}
	h.page.State = h.page.State.WithRow(-1)
	if v, err = locate(h, `{"line":"1"}`); err != nil || v.Effects[0].Before.Line != 0 || v.Effects[0].Before.ObjectIDs != nil {
		t.Errorf("%+v %v", v, err)
	}
}

func TestOpeningStopsBeingLiveWithItsLine(t *testing.T) {
	shown := newHost().page.State.Lines()
	for name, change := range map[string]func(*Page){
		"revision": func(p *Page) { p.Revision = "other" },
		"path":     func(p *Page) { p.Path = "other" },
		"read":     func(p *Page) { p.Read++ },
		"row":      func(p *Page) { p.State = p.State.WithContent(Target{}, ContentOf("", shown[:2])) },
		"commit": func(p *Page) {
			p.State = p.State.WithContent(Target{}, ContentOf("", append(shown[:2:2], gitread.BlameLine{Line: 3, OID: oidA})))
		},
		"line": func(p *Page) {
			p.State = p.State.WithContent(Target{}, ContentOf("", append(shown[:2:2], gitread.BlameLine{Line: 4, OID: oidB})))
		},
	} {
		h := newHost()
		v, err := locate(h, `{"line":"3"}`)
		if err != nil || !v.Live() {
			t.Fatal(err)
		}
		if change(&h.page); v.Live() {
			t.Error("still live with another", name)
		}
	}
}

func TestOpeningIsRefused(t *testing.T) {
	for _, c := range []struct {
		arguments, reason string
		change            func(*Page)
	}{
		{`{"line":"3"}`, "目标页面已关闭", func(p *Page) { p.Open = false }},
		{`{"line":"3"}`, "请等待读取完成", func(p *Page) { p.Reading = true }},
		{`{"line":"3"}`, "请等待读取完成", func(p *Page) { p.Unavailable = true }},
		{`{"line":"3"}`, "此命令需要应用窗口", func(p *Page) { p.Window = false }},
		{`{"line":"9"}`, "该行号不在当前 Blame 中", nil},
		{`{}`, "请先选择 Blame 行", func(p *Page) { p.State = p.State.WithRow(-1) }},
		{`{"line":"4"}`, "该行尚无可定位的提交", nil},
		{`{"line":"3","target":"` + oidA + `"}`, "Blame 行的提交已变化", nil},
	} {
		h := newHost()
		if c.change != nil {
			c.change(&h.page)
		}
		if v, err := locate(h, c.arguments); err == nil || !strings.Contains(err.Error(), c.reason) {
			t.Error(c.arguments, v, err, c.reason)
		}
	}
	if v, err := locate(newHost(), `{}`); err != nil || v.Commit != oidA || v.Target.Line != 2 {
		t.Error("the selected line is not the default", v, err)
	}
}

func TestArrangingColumnsSavesThem(t *testing.T) {
	h := newHost()
	e := commands(h).Run(t, "blame.columns", `{"columnOrder":["text","line","author","commit"]}`)
	featuretest.ExpectKinds(t, e, "reading.presentation.applied", "blame.columns.saved")
	want := []string{"text", "line", "author", "commit"}
	if !reflect.DeepEqual(h.columns.Order, want) || h.saved != 1 {
		t.Error(h.columns, h.saved)
	}
	effects := featuretest.Effects(e)
	if a, b := feature.PresentationFact.In(effects[0].Before), feature.PresentationFact.In(effects[0].After); a.Kind != "blame-columns" || a.Value == b.Value || b.Value != feature.PresentationFact.In(effects[1].After).Value || effects[1].After.Owner.PageID != "page" {
		t.Error(a, b)
	}
	// Saving may have failed before, so the same arrangement is saved again.
	e = commands(h).Run(t, "blame.columns", `{"columnOrder":["text","line","author","commit"]}`)
	if featuretest.ExpectKinds(t, e, "blame.columns.saved"); h.saved != 2 {
		t.Error(h.saved)
	}
	h.noFile = true
	e = commands(h).Run(t, "blame.columns", `{"reset":true}`)
	if featuretest.ExpectKinds(t, e, "reading.presentation.applied"); h.columns.Order != nil {
		t.Error(h.columns)
	}
	seen := feature.NewColumnsState(h.columns).Token
	h.columns = tablecolumns.Columns{Order: want}
	commands(h).Refuses(t, "blame.columns", `{"reset":true,"projectionToken":"`+seen+`"}`, "Blame列布局已变化")
	h.page.Unavailable = true
	commands(h).Refuses(t, "blame.columns", `{"reset":true}`, "仓库暂不可用")
	h.page.Unavailable, h.page.Unfinished = false, true
	commands(h).Refuses(t, "blame.columns", `{"reset":true,"projectionToken":"`+seen+`"}`, "请等待页面恢复完成")
	h.page.Unfinished, h.page.Open = false, false
	commands(h).Refuses(t, "blame.columns", `{"reset":true}`, "当前页面不支持Blame列布局")
	h.page.Open, h.page.Reading = true, true
	if _, err := commands(h).Prepare("blame.columns", `{"reset":true}`); err != nil {
		t.Error("columns wait for a read", err)
	}
}

func TestArrangingColumnsSaysHowFarItCame(t *testing.T) {
	for _, c := range []struct {
		change   func(*fakeHost)
		reason   string
		arranged bool
	}{
		{func(h *fakeHost) { h.refusals = 1 }, "阅读操作已失效", false},
		{func(h *fakeHost) { h.unsaved = errors.New("disk is full") }, "列布局已应用，会话保存失败：disk is full", true},
		{func(h *fakeHost) { h.refusals = 2 }, "列布局保存结算已失效", true},
	} {
		h := newHost()
		c.change(h)
		cs := commands(h)
		v, err := cs.Prepare("blame.columns", `{"columnOrder":["text","line","author","commit"]}`)
		if err != nil {
			t.Fatal(err)
		}
		if err := v.Apply(h, cs.Start(t, "blame.columns", v)); err == nil || err.Error() != c.reason || (h.columns.Order != nil) != c.arranged {
			t.Error(err, h.columns, c.reason)
		}
	}
}

func TestWhyNoLineCanBeSelected(t *testing.T) {
	for _, c := range []struct {
		change             func(*Page)
		selecting, opening string
	}{
		{func(*Page) {}, "", ""},
		{func(p *Page) { p.Covered, p.Reading = true, true }, "请先关闭当前面板", "请先关闭当前面板"},
		{func(p *Page) { p.Reading, p.Open = true, false }, "请等待读取完成", "请等待读取完成"},
		{func(p *Page) { p.Unfinished = true }, "请等待读取完成", "请等待读取完成"},
		{func(p *Page) { p.Open = false }, "请先打开 Blame 页面", "请先打开 Blame 页面"},
		{func(p *Page) { p.State = New() }, "当前 Blame 没有可操作的行", "当前 Blame 没有可操作的行"},
		{func(p *Page) { p.Elsewhere = true }, "", "此 Blame 属于其他工作区，请先切回来源工作区"},
	} {
		h := newHost()
		c.change(&h.page)
		if a, b := unavailable(h, feature.Question{Command: "blame.move"}), unavailable(h, feature.Question{Command: "blame.open"}); a != c.selecting || b != c.opening {
			t.Errorf("%q %q, want %q %q", a, b, c.selecting, c.opening)
		}
	}
}

func TestNavigationSaysWhereTheSelectionCanGo(t *testing.T) {
	s := newHost().page.State
	for row, want := range map[int]Navigation{
		-1: {},
		1:  {Line: 2, Commit: oidA, CanOpen: true, NextGroupLine: 3, PreviousGroupLine: 0},
		2:  {Line: 3, Commit: oidB, CanOpen: true, NextGroupLine: 4, PreviousGroupLine: 1},
		3:  {Line: 4, Commit: notYet, NextGroupLine: 5, PreviousGroupLine: 3},
		4:  {Line: 5, Commit: oidA, CanOpen: true, PreviousGroupLine: 4},
	} {
		want.Count, want.ProjectionToken, want.SelectionToken = 5, "lines", "selection"
		if got := s.WithRow(row).Navigation("lines", "selection"); *got != want {
			t.Errorf("row %d: %+v, want %+v", row, got, want)
		}
	}
}

func TestFormsStartAtTheSelectedLine(t *testing.T) {
	s := newHost().page.State
	for command, want := range map[string]map[string]string{
		"blame.move":    {"line": "2", "direction": "next", "reveal": "true"},
		"blame.select":  {"line": "2", "reveal": "true"},
		"blame.open":    {"line": "2"},
		"blame.columns": {"line": "2"},
	} {
		if got := s.FormValues(command); !reflect.DeepEqual(got, want) {
			t.Error(command, got)
		}
	}
	if got := New().FormValues("blame.open"); len(got) != 0 {
		t.Error("a line that is not selected", got)
	}
}
