package collaborationui

import (
	"fmt"
	"math"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"weak"

	"github.com/egoist/mygo/ui"
	"xggit/internal/collaboration"
)

func longDiscussion(size int, depth int) Model {
	m := Model{Expanded: true, Compact: true, VirtualDiscussion: true, Scene: "c1", PanelKey: "topic", DiscussionGeneration: 1}
	m.Threads = []collaboration.Thread{{ID: "thread", Root: "root"}}
	m.Comments = make([]collaboration.Comment, 0, size)
	m.Comments = append(m.Comments, collaboration.Comment{ID: "root", Thread: "thread", Body: "Root for windowed discussion"})
	for i := 1; i < size; i++ {
		id, parent := fmt.Sprint(i), "root"
		if depth > 1 && i%depth != 1 {
			parent = fmt.Sprint(i - 1)
		}
		m.Comments = append(m.Comments, collaboration.Comment{ID: id, Parent: parent, Thread: "thread", Body: fmt.Sprintf("Comment %04d %s", i, strings.Repeat("text ", i%4)), Actor: collaboration.Actor{Name: "QA"}})
	}
	return m
}

func applyDiscussionReport(m *Model, actions []Action) {
	for _, action := range actions {
		if action.Input.Kind == "scroll" && action.Input.Reading != nil {
			offset, _ := strconv.ParseFloat(action.Input.Body, 64)
			m.DiscussionReading = collaboration.DiscussionPosition{RowKey: action.Input.Reading.RowKey, Ordinal: action.Input.Reading.Ordinal, Offset: offset}
		}
		if action.ID == "collaboration.draft" {
			m.Draft.Title, m.Draft.Body = action.Input.Title, action.Input.Body
		}
	}
}

func TestWindowedDiscussionRetainsLogicalReading(t *testing.T) {
	m := longDiscussion(1000, 4)
	m.DiscussionReading = collaboration.DiscussionPosition{RowKey: "comment/402", Offset: 7.5, Ordinal: 403}
	render := func(c *ui.Context) { applyDiscussionReport(&m, Render(c, m)) }
	tt := ui.NewTester(render, 720, 430)
	tt.Frame()
	check := func(id string, offset float64) {
		t.Helper()
		if m.DiscussionReading.RowKey != "comment/"+id || math.Abs(m.DiscussionReading.Offset-offset) > 1 {
			t.Fatal(m.DiscussionReading)
		}
	}
	check("402", 7.5)
	if !tt.HasText("评论列表") || len(tt.Texts()) > 120 || tt.HasText("Root for windowed discussion") {
		t.Fatal("visible rows are not bounded or reading was not restored", len(tt.Texts()))
	}
	m.Comments = append(append(m.Comments[:1:1], collaboration.Comment{ID: "added", Thread: "thread", Parent: "root", Body: "new above"}), m.Comments[1:]...)
	m.DiscussionGeneration++
	tt.Frame()
	check("402", 7.5)
	tt.SetSize(404, 430)
	check("402", 7.5)
	m.Collapsed = map[string]bool{"401": true}
	tt.Frame()
	check("401", 0)
	m.Expanded = false
	tt.Frame()
	check("401", 0)
	m.Expanded = true
	tt.Frame()
	check("401", 0)
	cold := ui.NewTester(render, 404, 430)
	cold.Frame()
	check("401", 0)
	tt.Scroll(200, 200, 0, 410)
	tt.Frame()
	if m.DiscussionReading.Ordinal <= 403 {
		t.Fatal("scroll did not report an updated location", m.DiscussionReading)
	}
}

func TestWindowedDiscussionKeepsOffscreenComposer(t *testing.T) {
	m := longDiscussion(1000, 1)
	m.Publish = "comment.reply"
	m.Editing = "reply-to:root"
	m.Draft = collaboration.Request{Target: "thread", Parent: "root", DraftID: "page/reply-to:root", Body: "prefix"}
	input := &InputRuntime{}
	tt := ui.NewTester(func(c *ui.Context) { applyDiscussionReport(&m, Render(c, m, input)) }, 620, 470)
	if err := tt.Click("讨论草稿"); err != nil {
		t.Fatal(err)
	}
	tt.Command("selectAll")
	tt.Compose("候选", 2)
	if captured, ok := input.ReadInput(); !ok || !captured.Composing {
		t.Fatalf("missing initial composition: %+v", captured)
	}
	tt.Scroll(270, 340, 0, 18000)
	tt.Frame()
	if m.DiscussionReading.Ordinal < 200 {
		t.Fatal("fixture did not leave the input row", m.DiscussionReading)
	}
	tt.SetSize(420, 470)
	if captured, ok := input.ReadInput(); !ok || !captured.Composing {
		t.Fatalf("composition lost out of view: %+v", captured)
	}
	tt.Type("确认")
	tt.Frame()
	if m.Draft.Body != "确认" {
		t.Fatalf("confirmed text did not reach the original draft: %q", m.Draft.Body)
	}
	tt.Command("selectAll")
	tt.Command("copy")
	if tt.Clipboard() != "确认" {
		t.Fatal("clipboard no longer sees the focused draft", tt.Clipboard())
	}
}

func BenchmarkDiscussionRendering(b *testing.B) {
	for _, size := range []int{100, 1000, 3000} {
		for _, depth := range []int{1, 12} {
			for _, width := range []int{490, 920} {
				for _, windowed := range []bool{false, true} {
					b.Run(fmt.Sprintf("%d/depth=%d/width=%d/window=%t", size, depth, width, windowed), func(b *testing.B) {
						m := longDiscussion(size, depth)
						m.VirtualDiscussion = windowed
						tt := ui.NewTester(func(c *ui.Context) { applyDiscussionReport(&m, Render(c, m)) }, width, 450)
						tt.Frame()
						for b.Loop() {
							tt.Frame()
						}
					})
				}
			}
		}
	}
}

func TestWindowedDiscussionReleasesDetachedPanel(t *testing.T) {
	for round := range 3 {
		m := longDiscussion(1000, 6)
		mounted := true
		var cached weak.Pointer[discussionListState]
		tt := ui.NewTester(func(c *ui.Context) {
			if !mounted {
				ui.Text(c.Key("other-page"), "Other page")
				return
			}
			root := ui.Column(c.Key("test-panel")).Fill()
			cached = weak.Make(ui.Local(root, "discussion-list/"+m.PanelKey, func() discussionListState { return discussionListState{} }))
			root.Children(func() {
				_, _ = renderWindowedDiscussion(c, root, m, nil, nil)
			})
		}, 700, 450)
		if cached.Value() == nil {
			t.Fatal("initial panel did not allocate a list cache")
		}
		mounted = false
		for range 8 {
			tt.Frame()
			runtime.GC()
		}
		if cached.Value() != nil {
			t.Fatalf("unmounted panel retained its row topology in round %d", round)
		}
		runtime.KeepAlive(tt)
	}
}
