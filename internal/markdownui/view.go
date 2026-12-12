// Package markdownui owns the complete Markdown reading UI. It has no business
// object, command callback, storage or execution service. Semantic events are
// finite values consumed by the execution host after rendering.
package markdownui

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
	"xggit/internal/markdownview"
	"xggit/internal/previewresource"
	"xggit/internal/viewui"
)

type ActionKind uint8

const (
	OutlineVisible ActionKind = iota + 1
	OutlineFilter
	OutlineHeading
	DiagramMode
	CopyDiagram
	CopyCode
)

type Action struct {
	Kind       ActionKind
	Index      int
	Key, Value string
	Visible    bool
}
type Report struct {
	Actions        []Action
	Input          ui.Element
	HasReading     bool
	X, Y           float32
	ConsumedTarget bool
	Target         int
}
type Style struct {
	Outline, Copy, InputBorder ui.Color
	Decorated                  bool
}
type diagramKey struct {
	source string
	dark   bool
}

// RenderData caps either dimension at 4096 pixels. Reserve the worst-case
// RGBA cost until the first result gives us its actual size.
const diagramMaxBytes = 4096 * 4096 * 4
const diagramBudget = 2 * diagramMaxBytes

// WebKit evaluates one graph at a time; do not overlap a second full-sized decode.
const diagramParallel = 1

type diagramPreview struct {
	hidden  chan struct{}
	discard bool
	mu      sync.Mutex
	bitmap  *ui.Bitmap
	failure string
	done    bool
	// The UI goroutine owns visibility, dimensions and scheduling.
	visible       uint64
	width, height int
	limited       bool
	pending       bool
}

// DiagramBudget is shared by the Markdown views of one window. Only the UI
// thread changes its entries. A worker publishes its result under the entry lock.
type DiagramBudget struct {
	entries []*diagramPreview
}

func (b *DiagramBudget) usage() (pending, used int) {
	live := b.entries[:0]
	for _, state := range b.entries {
		state.mu.Lock()
		switch {
		case state.bitmap != nil:
			w, h := state.bitmap.Size()
			used += 4 * w * h
			live = append(live, state)
		case state.pending && !state.done:
			pending++
			used += diagramMaxBytes
			live = append(live, state)
		}
		state.mu.Unlock()
	}
	clear(b.entries[len(live):])
	b.entries = live
	return pending, used
}

// Runtime is exclusively component state: native scrolling, SDK caches, render
// results and the current detached frame. It never contains a business owner.
type Runtime struct {
	outlineIndex          int
	outlineFilter         string
	outlineOpen           bool
	jumpAt                int
	jumpUntil             time.Time
	failureDetail         string
	style                 Style
	copied                map[string]time.Time
	checkIcon             *ui.SVG
	identity              string
	client                previewresource.Client
	budget                *DiagramBudget
	frame                 markdownview.Snapshot
	options               *markdown.Options
	scroll                ui.ScrollState
	viewportTop           float32
	mounted               bool
	readingVersion        uint64
	target                int
	report                Report
	states                map[diagramKey]*diagramPreview
	diagramFrame          uint64
	queue                 []diagramKey
	outlineIcon, copyIcon *ui.SVG
}

func New(identity string, client previewresource.Client, budget *DiagramBudget) *Runtime {
	r := &Runtime{budget: budget, identity: identity, client: client, target: -1, states: map[diagramKey]*diagramPreview{}, copied: map[string]time.Time{}}
	r.outlineIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="M9 5h12M9 12h12M9 19h12M3 5h1M3 12h1M3 19h1"/></svg>`))
	r.copyIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><rect x="8" y="8" width="12" height="13" rx="1"/><path d="M16 8V3H3v13h5"/></svg>`))
	r.checkIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><path d="m5 12 4 4L19 6"/></svg>`))
	r.options = &markdown.Options{CodeBlock: r.codeBlock, LoadImage: client.LoadImage, Block: r.block, Code: map[string]func(*ui.Context, *markdown.CodeBlockView){"mermaid": r.mermaid}}
	return r
}
func (r *Runtime) present(frame markdownview.Snapshot) bool {
	if r == nil || r.identity == "" || frame.Values().Owner.Body != r.identity {
		return false
	}
	r.options.WrapCode = frame.Values().WrapCode
	r.frame = frame
	return true
}
func (r *Runtime) result() Report {
	v := r.report
	r.report = Report{}
	return v
}
func iconButton(c *ui.Context, image *ui.SVG, label string, color ui.Color) ui.Element {
	b := ui.ButtonBase(c).Role(ui.RoleButton).Label(label).Tooltip(label).Size(26, 24).Shrink(0).Radius(3)
	if b.Hovered() || b.FocusVisible() {
		b.Background(c.Theme().SurfaceHover)
	}
	b.Children(func() { ui.Icon(c, image).Size(14, 14).Shrink(0).TextColor(color) })
	return b
}
func (r *Runtime) Outline(c *ui.Context, frame markdownview.Snapshot, style Style) Report {
	if !r.present(frame) || frame.HeadingCount() == 0 {
		return Report{}
	}
	v := frame.Values()
	c = c.Key(struct{ Body, Scene, Part string }{r.identity, v.Owner.Scene, "outline"})
	button := iconButton(c, r.outlineIcon, v.Labels.Outline, style.Outline).Disabled(v.ReadOnly)
	if button.Clicked() {
		r.report.Actions = append(r.report.Actions, Action{Kind: OutlineVisible, Visible: !v.Open})
	}
	open := v.Open
	if !open {
		r.outlineOpen = false
	}
	ui.Popover(c, button, &open, func() {
		width := min(float32(300), max(float32(146), c.Root().Bounds().W*.33))
		ui.Column(c).Width(width).MaxWidth(400).Padding(6).Gap(4).Children(func() {
			edit := viewui.TextInput(c, v.InputKey, v.InputLifetime, v.Filter, viewui.TextDecoration{Border: style.InputBorder, Decorated: style.Decorated})
			r.report.Input = edit.Element
			if edit.Element.FillWidth().Label(v.Labels.Filter).Placeholder(v.Labels.FilterPlaceholder).Changed() {
				r.report.Actions = append(r.report.Actions, Action{Kind: OutlineFilter, Value: edit.Value})
			}
			matches := []markdownview.Heading{}
			query := strings.ToLower(v.Filter)
			for index := 0; index < frame.HeadingCount(); index++ {
				heading, _ := frame.Heading(index)
				if strings.Contains(strings.ToLower(heading.Title), query) {
					matches = append(matches, heading)
				}
			}
			reveal := !r.outlineOpen || v.Filter != r.outlineFilter
			if reveal {
				r.outlineIndex = 0
			}
			r.outlineOpen, r.outlineFilter = true, v.Filter
			r.outlineIndex = max(0, min(r.outlineIndex, len(matches)-1))
			composing := edit.Element.Composing()
			edit.Element.HandleInput(func(ev ui.InputEvent) bool {
				return composing && ev.Kind == ui.InputKeyDown && (ev.Key == ui.KeyEnter || ev.Key == ui.KeyUp || ev.Key == ui.KeyDown || ev.Key == ui.KeyEscape)
			})
			if !v.ReadOnly && !composing && !edit.Element.Changed() && len(matches) > 0 {
				if edit.Element.Shortcut(0, ui.KeyDown) {
					r.outlineIndex = min(r.outlineIndex+1, len(matches)-1)
					reveal = true
				}
				if edit.Element.Shortcut(0, ui.KeyUp) {
					r.outlineIndex = max(0, r.outlineIndex-1)
					reveal = true
				}
				if edit.Element.Submitted() {
					r.report.Actions = append(r.report.Actions, Action{Kind: OutlineHeading, Index: matches[r.outlineIndex].Position})
				}
			}
			_, height := c.Size()
			ui.Scroll(c).FillWidth().MaxHeight(min(float32(320), max(float32(60), height-112))).Children(func() {
				for index, heading := range matches {
					ui.Column(c.Key(heading.Position)).FillWidth().Children(func() {
						b := ui.ButtonBase(c).Role(ui.RoleButton).Label(v.Labels.Heading+heading.Title).FillWidth().MinWidth(0).Padding(5, 6).Radius(3)
						current := index == r.outlineIndex && edit.Element.Focused()
						if b.FocusVisible() || reveal && index == r.outlineIndex {
							b.ScrollIntoView()
						}
						if current {
							b.Background(c.Theme().Selection)
						} else if b.Hovered() || b.FocusVisible() {
							b.Background(c.Theme().SurfaceHover)
						}
						b.Children(func() {
							ui.Row(c).FillWidth().MinWidth(0).Gap(4).Children(func() {
								ui.Box(c).Width(float32(heading.Level-1) * 10).Shrink(0)
								ui.Text(c, heading.Title).Tooltip(heading.Title).FontSize(11).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
							})
						})
						if b.Clicked() {
							r.report.Actions = append(r.report.Actions, Action{Kind: OutlineHeading, Index: heading.Position})
						}
					})
				}
				if len(matches) == 0 {
					ui.Column(c).FillWidth().Gap(3).Padding(4).Children(func() {
						ui.Text(c, v.Labels.NoHeadings).FontSize(11).TextColor(c.Theme().TextMuted)
						if ui.Button(c, v.Labels.Clear).Disabled(v.ReadOnly).Clicked() {
							r.report.Actions = append(r.report.Actions, Action{Kind: OutlineFilter, Value: ""})
							edit.Element.Focus()
						}
					})
				}
			})
		})
	}).Label(fmt.Sprintf("%s · %d", v.Labels.Outline, frame.HeadingCount()))
	if !open && v.Open {
		r.report.Actions = append(r.report.Actions, Action{Kind: OutlineVisible, Visible: false})
	}
	return r.result()
}
func (r *Runtime) Document(c *ui.Context, frame markdownview.Snapshot, style Style) Report {
	if !r.present(frame) {
		return Report{}
	}
	v := frame.Values()
	r.style = style
	if !r.mounted || r.readingVersion != v.Reading.Version {
		r.scroll.X, r.scroll.Y = v.Reading.X, v.Reading.Y
		r.readingVersion = v.Reading.Version
		r.mounted = true
	}
	r.target = v.Target
	c = c.Key(struct{ Body, Scene, Part string }{r.identity, v.Owner.Scene, "document"})
	area := ui.Scroll(c).Grow(1).FillWidth().Padding(15).TrackScroll(&r.scroll)
	r.viewportTop = area.Bounds().Y
	r.diagramFrame++
	r.queue = r.queue[:0]
	area.Children(func() { markdown.View(c, v.Source, r.options) })
	r.scheduleDiagrams(c)
	r.report.HasReading = true
	r.report.X, r.report.Y = r.scroll.X, r.scroll.Y
	return r.result()
}

// The block hook owns only native layout and scroll consumption. It never
// clears the business request; its bounded acknowledgement goes to the host.
func (r *Runtime) block(c *ui.Context, d *parser.Document, index int) bool {
	if d.Block(index).Kind != parser.Heading {
		return false
	}
	marker := ui.Box(c).Width(1).Height(0).Shrink(0)
	if r.target == d.Block(index).Start && marker.Bounds().W > 0 {
		r.scroll.Y = max(float32(0), r.scroll.Y+marker.Bounds().Y-r.viewportTop-15)
		r.report.ConsumedTarget, r.report.Target = true, r.target
		r.jumpAt, r.jumpUntil = r.target, c.Now().Add(1200*time.Millisecond)
		r.target = -1
	}
	if r.jumpAt == d.Block(index).Start && c.Now().Before(r.jumpUntil) {
		marker.Children(func() {
			ui.Box(c).Absolute().Left(-9).Top(3).Size(3, 18).Radius(1).Background(c.Theme().Accent).PassThrough()
		})
		c.After(r.jumpUntil.Sub(c.Now()))
	}
	return false
}
func (r *Runtime) mermaid(c *ui.Context, b *markdown.CodeBlockView) {
	diagram, known := r.frame.CodeBlock(b.Index)
	if b.Open || !known {
		r.codeBlock(c, b)
		return
	}
	v := r.frame.Values()
	block := ui.Column(c).FillWidth().MinWidth(0).Gap(4)
	near := block.InViewMargin(100)
	key := diagramKey{b.Code(), c.Theme().Dark}
	state := r.states[key]
	failure := ""
	if state != nil && diagram.Mode != "source" {
		state.mu.Lock()
		failure = state.failure
		state.mu.Unlock()
	}
	block.Children(func() {
		sourceBody := func() {
			ui.Column(c).FillWidth().MinWidth(0).Background(c.Theme().Surface).Border(1, c.Theme().Border).Radius(c.Theme().Radius).Clip().Children(func() { b.Body(c) })
		}
		ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Mermaid").FontSize(11).TextColor(c.Theme().TextMuted).Grow(1)
			if failure != "" {
				// The source is a fallback. Persist source mode only on explicit choice.
				button := ui.ButtonBase(c).Role(ui.RoleButton).Label(v.Labels.Source).Padding(3, 7).Background(c.Theme().Selection).Radius(3).Disabled(v.ReadOnly)
				button.Children(func() { ui.Text(c, v.Labels.Source).FontSize(11) })
				if button.Clicked() {
					r.report.Actions = append(r.report.Actions, Action{Kind: DiagramMode, Index: b.Index, Key: diagram.Key, Value: "source"})
				}
			} else {
				mode := 0
				if diagram.Mode == "source" {
					mode = 1
				}
				if ui.Segmented(c, &mode, v.Labels.Graph, v.Labels.Source).Disabled(v.ReadOnly).Changed() {
					value := "graph"
					if mode == 1 {
						value = "source"
					}
					r.report.Actions = append(r.report.Actions, Action{Kind: DiagramMode, Index: b.Index, Key: diagram.Key, Value: value})
				}
			}
			copyButton := ui.ButtonBase(c).Role(ui.RoleButton).Label(v.Labels.Copy).Tooltip(v.Labels.Copy).Gap(4).Padding(3, 5).Radius(3).Disabled(v.ReadOnly)
			if copyButton.Hovered() || copyButton.FocusVisible() {
				copyButton.Background(c.Theme().SurfaceHover)
			}
			copyButton.Children(func() {
				icon, label := r.copyIcon, v.Labels.CopyLabel
				if until := r.copied[diagram.Key].Add(2 * time.Second); c.Now().Before(until) {
					icon, label = r.checkIcon, v.Labels.Copied
					c.After(until.Sub(c.Now()))
				}
				ui.Icon(c, icon).Size(13, 13).TextColor(c.Theme().TextMuted)
				ui.Text(c, label).FontSize(11).TextColor(c.Theme().TextMuted)
			})
			if copyButton.Clicked() {
				r.report.Actions = append(r.report.Actions, Action{Kind: CopyDiagram, Index: b.Index, Key: diagram.Key})
			}
		})
		if failure != "" {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, v.Labels.Failed).MinWidth(0).Shrink(1).FontSize(11).TextColor(c.Theme().Warning).Tooltip(failure)
				label := v.Labels.Details
				if r.failureDetail == diagram.Key {
					label = v.Labels.HideDetails
				}
				if label != "" && ui.Button(c, label).Clicked() {
					if r.failureDetail == diagram.Key {
						r.failureDetail = ""
					} else {
						r.failureDetail = diagram.Key
					}
				}
			})
			if r.failureDetail == diagram.Key {
				ui.Text(c, failure).FillWidth().FontSize(11).TextColor(c.Theme().TextMuted)
			}
			sourceBody()
			return
		}
		if diagram.Mode == "source" {
			sourceBody()
			return
		}
		if near {
			if state == nil {
				state = &diagramPreview{}
				r.states[key] = state
			}
			if state.visible != r.diagramFrame {
				state.visible = r.diagramFrame
				r.queue = append(r.queue, key)
			}
		}
		if state != nil {
			state.mu.Lock()
			bitmap := state.bitmap
			state.mu.Unlock()
			if bitmap != nil && near {
				w, h := bitmap.Size()
				ui.Image(c, bitmap).Width(float32(w) / 2).MaxWidthPercent(100).AspectRatio(float32(w) / float32(h)).Label(v.Labels.Image)
				return
			}
			if near && state.limited {
				ui.Text(c, v.Labels.Waiting).FontSize(11).TextColor(c.Theme().TextMuted)
			}
			if state.height > 0 {
				ui.Box(c).Width(float32(state.width) / 2).MaxWidthPercent(100).AspectRatio(float32(state.width) / float32(state.height))
				return
			}
		}
		if near && state != nil && state.limited {
			ui.Box(c).MinHeight(56)
			return
		}
		ui.Text(c, v.Labels.Loading).MinHeight(72).FontSize(11).TextColor(c.Theme().TextMuted)
	})
}

// Reconcile after the entire layout: duplicate blocks may reference the
// same image and a later instance can still be visible.
func (r *Runtime) scheduleDiagrams(c *ui.Context) {
	for _, state := range r.states {
		state.mu.Lock()
		if state.bitmap != nil {
			state.width, state.height = state.bitmap.Size()
			if state.visible != r.diagramFrame {
				state.bitmap = nil
				state.done = false
				state.pending = false
			}
		}
		if state.pending && !state.done && state.visible != r.diagramFrame && !state.discard {
			close(state.hidden)
			state.discard = true
		}
		if state.pending && state.done {
			if state.discard {
				state.discard = false
				state.done = false
			}
			state.pending = false
		}
		state.mu.Unlock()
	}
	pending, used := r.budget.usage()
	for _, key := range r.queue {
		state := r.states[key]
		state.mu.Lock()
		start := !state.pending && !state.done
		limited := start && pending == 0 && used+diagramMaxBytes > diagramBudget
		if state.limited != limited {
			state.limited = limited
			c.Invalidate()
		}
		if start && pending < diagramParallel && used+diagramMaxBytes <= diagramBudget {
			if !r.client.Active() {
				state.done, state.failure = true, "派生读取已失效"
				c.Invalidate()
			} else {
				state.hidden = make(chan struct{})
				state.pending = true
			}
		}
		run := start && state.pending
		state.mu.Unlock()
		if run {
			r.budget.entries = append(r.budget.entries, state)
			pending++
			used += diagramMaxBytes
			r.requestDiagram(c, key, state)
		}
	}
}
func (r *Runtime) requestDiagram(c *ui.Context, key diagramKey, state *diagramPreview) {
	hidden := state.hidden
	client, source, dark, services := r.client, key.source, key.dark, c.Services()
	go func() {
		bitmap, err := client.RenderVisibleDiagram(source, dark, hidden)
		state.mu.Lock()
		state.done = true
		if !state.discard {
			state.bitmap = bitmap
		}
		if err != nil && !state.discard {
			state.failure = err.Error()
		}
		state.mu.Unlock()
		services.Invalidate() // The foreground tab may be waiting for this reservation.
	}()
}

// ReleaseDiagrams drops the previous viewport's images when a different
// document is mounted. A late result belongs only to its detached entry.
func (r *Runtime) ReleaseDiagrams() {
	for _, state := range r.states {
		state.mu.Lock()
		if state.bitmap != nil {
			state.width, state.height = state.bitmap.Size()
			state.bitmap = nil
		}
		if state.pending && !state.done {
			if !state.discard {
				close(state.hidden)
			}
			state.discard = true
		} else {
			state.pending = false
			state.discard = false
			state.done = state.failure != ""
		}
		state.mu.Unlock()
	}
	r.queue = nil
}

// CopyCompleted is a component-only animation acknowledgement. The host calls
// it after clipboard.copy succeeds; a click alone never claims business success.
func (r *Runtime) CopyCompleted(index int, key string) {
	b, ok := r.frame.CodeBlock(index)
	if ok && b.Key == key {
		r.copied[key] = time.Now()
	}
}
func (r *Runtime) codeBlock(c *ui.Context, b *markdown.CodeBlockView) {
	th := markdown.DefaultTheme(c.Theme())
	ui.Column(c).Direction(ui.LeftToRight).Background(th.CodeBlockBackground).Border(1, th.CodeBlockBorder).Radius(th.CodeBlockRadius).AlignSelf(ui.Stretch).Clip().Role(ui.RoleGroup).Label("Code (" + b.Language + ")").Children(func() {
		ui.Row(c).AlignItems(ui.Center).Padding(th.FontSize*0.35, th.FontSize*0.4, 0, th.FontSize*th.CodeBlockPadding).Children(func() {
			ui.Text(c, b.Language).FontSize(th.FontSize * 0.8).TextColor(th.Muted).Unselectable()
			ui.Spacer(c)
			v := r.frame.Values()
			block, known := r.frame.CodeBlock(b.Index)
			btn := ui.ButtonBase(c).Padding(th.FontSize*0.2, th.FontSize*0.45).Radius(5).Gap(th.FontSize * 0.3).Label(v.Labels.CodeCopy).Disabled(b.Open || !known || v.ReadOnly)
			if btn.Hovered() && !b.Open {
				btn.Background(th.Text.Alpha(0.08))
			}
			copied := r.copied[block.Key]
			btn.Children(func() {
				icon, label := r.copyIcon, v.Labels.CopyLabel
				if !copied.IsZero() && c.Now().Sub(copied) < 2*time.Second {
					icon, label = r.checkIcon, v.Labels.Copied
				}
				ui.Icon(c, icon).Size(th.FontSize*0.95, th.FontSize*0.95).TextColor(th.Muted)
				ui.Text(c, label).FontSize(th.FontSize * 0.8).TextColor(th.Muted)
			})
			if !copied.IsZero() && c.Now().Sub(copied) < 2*time.Second {
				c.After(2 * time.Second)
			}
			if btn.Clicked() {
				r.report.Actions = append(r.report.Actions, Action{Kind: CopyCode, Index: b.Index, Key: block.Key})
			}
		})
		b.Body(c)
	})
}

// SnapshotReading observes the latest native layout, including a clamp applied
// after Document returned. It is a value snapshot, never a shared ScrollState.
func (r *Runtime) SnapshotReading() (string, markdownview.Reading, bool) {
	if r == nil || !r.mounted || r.frame.Values().ReadOnly {
		return "", markdownview.Reading{}, false
	}
	return r.identity, markdownview.Reading{X: r.scroll.X, Y: r.scroll.Y, Version: r.readingVersion}, true
}
