package app

import (
	"encoding/json"
	"fmt"
	"image/png"
	"os"
	"reflect"
	"strings"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Actual laid-out rectangles, rather than a fixed reserve height: options wrap
// onto a third row in a narrow split pane, and the other side must move with it.
func TestReadingDockNarrowLayout(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		for _, theme := range []string{"accent-light", "accent-dark"} {
			for _, width := range []int{240, 410, 720} {
				for _, mode := range []string{"source", "old", "new", "both", "mixed", "unified"} {
					t.Run(fmt.Sprintf("%s/%s/%d/%s", locale, theme, width, mode), func(t *testing.T) {
						code := textCode("test.txt", []byte(strings.Repeat("cat Cat dog\n", 100)))
						code.Label = "Source viewport"
						d := &stdreader.DiffState{DiffState: editor.DiffState{Old: code.Buffer, New: editor.NewBuffer(strings.Repeat("cat Cat new\n", 100))}}
						if mode == "unified" {
							d.Layout = editor.DiffUnified
						}
						a := dockReaderApp(t, code, d, mode == "source")
						controls := []stdreader.ReadingControl{code.ReadingControl()}
						if mode != "source" {
							controls = nil
							if mode == "old" || mode == "both" || mode == "mixed" {
								controls = append(controls, d.ReadingControl(editor.DiffOld))
							}
							if mode != "old" {
								controls = append(controls, d.ReadingControl(editor.DiffNew))
							}
						}
						for i, ctl := range controls {
							if mode == "mixed" && i == 1 {
								line := "85"
								ctl.ConfigureGoTo(&line)
							} else {
								ctl.ConfigureFind("cat", stdreader.FindOptions{})
							}
						}
						p := a.current().current()
						setBodySourceFixture(p, code)
						setBodyDiffFixture(p, d)
						var panels []ui.Rect
						tt := ui.NewTester(func(c *ui.Context) {
							c.SetTheme(colors.Theme(theme))
							panels = nil
							register := func(p ui.Element) { panels = append(panels, p.Bounds()) }
							if mode == "source" {
								renderFileBodyTextFixture(t, c, a, a.current().current(), register)
							} else {
								renderFileBodyTextFixture(t, c, a, a.current().current(), register)
							}
						}, width, 160)
						tt.SetLocale(locale)
						settleKeyboard(tt)
						viewportWidth := width
						check := func() {
							t.Helper()
							if len(panels) != len(controls) {
								t.Fatal("missing companion bars", panels)
							}
							label := "Source viewport"
							if mode != "source" {
								label = "New text"
								if _, ok := tt.Find(label); !ok {
									label = "新文本"
								}
							}
							viewport, ok := tt.Find(label)
							if !ok || viewport.H < 25 {
								t.Fatal("text viewport missing or squeezed out", label, viewport, tt.Texts())
							}
							for _, p := range panels {
								if p.X < 0 || p.X+p.W > float32(viewportWidth)+1 || p.Y+p.H > viewport.Y+.1 || p.H < 40 {
									t.Fatal("bar outside pane or covering text", p, viewport)
								}
							}
							for i, panel := range panels {
								pane := viewport
								if i == 0 && (mode == "old" || mode == "both" || mode == "mixed") {
									old, found := tt.Find("Old text")
									if !found {
										old, found = tt.Find("旧文本")
									}
									if !found {
										t.Fatal("old diff viewport missing")
									}
									pane = old
								}
								// Both edges track the actual pane, including its fixed marker rail.
								if panel.X != pane.X || panel.W != pane.W {
									t.Fatal("companion bar does not align with its viewport", panel, pane)
								}
							}
							for _, s := range []string{"查找文本", "关闭文件内查找", "区分大小写", "全词匹配", "正则表达式", "仅选中范围", "上一个匹配", "下一个匹配"} {
								r, ok := tt.Find(english.Text([]string{locale})(s))
								contained := false
								for _, panel := range panels {
									contained = contained || r.X >= panel.X && r.Y >= panel.Y && r.X+r.W <= panel.X+panel.W+.1 && r.Y+r.H <= panel.Y+panel.H+.1
								}
								if !ok || !contained || r.W < 16 || r.H < 16 || r.Y+r.H > viewport.Y+.1 {
									t.Fatal("find control clipped or overlaps text", s, r, viewport)
								}
							}
						}
						check()
						// Resizing must reflow without changing query, match or focus state.
						target := "new"
						if mode == "source" {
							target = "source"
						} else if mode == "old" || mode == "both" || mode == "mixed" {
							target = "old"
						}
						before := bodyReaderViewForTest(t, p, target).Reading
						tt.SetSize(width+43, 160)
						settleKeyboard(tt)
						viewportWidth = width + 43
						check()
						if after := bodyReaderViewForTest(t, p, target).Reading; after.Find != before.Find || !reflect.DeepEqual(after.Selections, before.Selections) {
							t.Fatal("reflow navigated or lost query")
						}
						if dir := os.Getenv("XGGIT_READING_DOCK_EVIDENCE"); dir != "" && locale == "en" && theme == "accent-light" && mode == "mixed" && viewportWidth == 453 {
							f, err := os.Create(dir + "/isolated-mixed.png")
							if err != nil {
								t.Fatal(err)
							}
							defer f.Close()
							if err = png.Encode(f, tt.Image()); err != nil {
								t.Fatal(err)
							}
						}
					})
				}
			}
		}
	}
}

func TestReadingDockLargeMatchCountFitsPane(t *testing.T) {
	d := &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer(""), New: editor.NewBuffer(strings.Repeat("cat\n", 100000))}}
	ctl := d.ReadingControl(editor.DiffNew)
	ctl.ConfigureFind("cat", stdreader.FindOptions{})
	ctl.FindPrevious() // The longest counter, rather than the short "1 of N".
	a := dockReaderApp(t, nil, d, false)
	var panel ui.Rect
	tt := ui.NewTester(func(c *ui.Context) {
		renderFileBodyTextFixture(t, c, a, a.current().current(), func(p ui.Element) { panel = p.Bounds() })
	}, 240, 160)
	settleKeyboard(tt)
	for _, label := range []string{"查找文本", "上一个匹配", "下一个匹配"} {
		r, ok := tt.Find(label)
		if !ok || r.X < panel.X || r.X+r.W > panel.X+panel.W+.1 || r.W < 16 {
			t.Fatal("large counter pushed control outside its pane", label, r, panel)
		}
	}
}

func TestReadingDockGoToCloseAndRestore(t *testing.T) {
	a, _, p, tt := keyboardFixture(t)
	p.installPageState(p.WithPreview(1))
	setBodySourceFixture(p, textCode("test.go", []byte(strings.Repeat("cat Cat\n", 100))))
	installFileBodyFixture(p)
	tt.SetSize(640, 480)
	themeRun(t, a, "content.find", textExample{Target: "source", Query: cmdexec.Text("cat"), CaseSensitive: cmdexec.Bool(true)})
	settleKeyboard(tt)
	themeRun(t, a, "content.goto", textExample{Target: "source", Line: "85"})
	settleKeyboard(tt)
	before := p.fileBodyReadingValue().Code
	if !before.GoToOpen || before.FindOpen {
		t.Fatal("same-side bars overlap")
	}
	data, err := json.Marshal(capturePage(p))
	if err != nil {
		t.Fatal(err)
	}
	var saved savedPage
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	q := newPage(p.repo, "history", "history")
	applyPageInputs(q, saved)
	q.files, q.State = p.files, q.WithFile(p.File()).WithCommit(p.Commit())
	q.files = q.files.Arranged(q.Mode() == 1, true)
	setBodySourceFixture(q, textCode("test.go", []byte(strings.Repeat("cat Cat\n", 100))))
	installFileBodyFixture(q)
	restoreReadingPreview(q)
	a.current().pages.Replace(a.current().pages.Index(), q)
	settleKeyboard(tt)
	after := q.fileBodyReadingValue().Code
	if !after.GoToOpen || after.GoToText != "85" || after.GoToOrigin == nil || !reflect.DeepEqual(before.Selections, after.Selections) || after.Y != before.Y {
		t.Fatal("docked restore replayed jump or lost draft/origin", before, after)
	}
	if err := tt.Click(a.tr("关闭文件跳行")); err != nil {
		t.Fatal(err)
	}
	settleKeyboard(tt)
	after = q.fileBodyReadingValue().Code
	if after.GoToOpen || after.GoToText != "85" || !reflect.DeepEqual(after.Selections, before.Selections) || after.Y != before.GoToOrigin.Y {
		t.Fatal("close did not cancel via original engine", after, a.error)
	}
	themeRun(t, a, "content.find", textExample{Target: "source"})
	settleKeyboard(tt)
	if got := q.fileBodyReadingValue().Code; !got.FindOpen || got.Find != "cat" || !got.CaseSensitive {
		t.Fatal("switching bars lost find settings", got)
	}
}

func TestReadingDockTextHitWheelAndClose(t *testing.T) {
	for _, mode := range []string{"source", "split", "unified"} {
		t.Run(mode, func(t *testing.T) {
			body := strings.Repeat("cat Cat dog\n", 100)
			st := textCode("test.txt", []byte(body))
			st.Label = "Source viewport"
			d := &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer(body), New: editor.NewBuffer(body)}}
			if mode == "unified" {
				d.Layout = editor.DiffUnified
			}
			a := dockReaderApp(t, st, d, mode == "source")
			p := a.current().current()
			target := "source"
			label := st.Label
			if mode != "source" {
				target, label = "new", "New text"
			}
			themeRun(t, a, "reader.control", readerInput{Scope: "page", Target: target, Mode: "find", Query: cmdexec.Text("cat")})
			tt := ui.NewTester(func(c *ui.Context) {
				if mode == "source" {
					renderFileBodyTextFixture(t, c, a, a.current().current(), nil)
				} else {
					renderFileBodyTextFixture(t, c, a, a.current().current(), nil)
				}
			}, 320, 160)
			settleKeyboard(tt)
			r, _ := tt.Find(label)
			// The top text row is a text hit target, never the search field or
			// hunk overlay. Its gutter and body begin below all wrapped actions.
			tt.ClickAt(r.X+70, r.Y+6)
			settleKeyboard(tt)
			if bodyReaderViewForTest(t, p, target).Cursor.Line != 0 {
				t.Fatal("first text row covered or hit testing offset", bodyReaderViewForTest(t, p, target).Cursor)
			}
			tt.Wheel(r.X+r.W-15, r.Y+r.H/2, 0, 90)
			settleKeyboard(tt)
			a.current().current().captureBodyComponentPose()
			if bodyReaderViewForTest(t, p, target).Reading.Y <= 0 {
				t.Fatal("text viewport wheel intercepted")
			}
			if mode == "split" && p.fileBodyReadingValue().Diff.Sides[0].Y != bodyReaderViewForTest(t, p, target).Reading.Y {
				t.Fatal("split scrolling lost alignment")
			}
			themeRun(t, a, "reader.control", readerInput{Scope: "page", Target: target, Mode: "find.close"})
			settleKeyboard(tt)
			closed, _ := tt.Find(label)
			if closed.Y != 0 || closed.H != 160 || bodyReaderViewForTest(t, p, target).Reading.Find != "cat" {
				t.Fatal("closed bar leaves a blank reserve or loses query", closed)
			}
			line := "95"
			themeRun(t, a, "reader.control", readerInput{Scope: "page", Target: target, Mode: "goto", Line: line})
			settleKeyboard(tt)
			input, ok := tt.Find("跳转到行")
			viewport, _ := tt.Find(label)
			if !ok || input.X < r.X || input.X+input.W > r.X+r.W || input.Y+input.H > viewport.Y {
				t.Fatal("goto field outside its pane or covering text", input, viewport)
			}
			themeRun(t, a, "reader.control", readerInput{Scope: "page", Target: target, Mode: "goto.apply"})
			settleKeyboard(tt)
			if bodyReaderViewForTest(t, p, target).Cursor.Line != 94 || bodyReaderViewForTest(t, p, target).Reading.GoToOpen {
				t.Fatal("last-page target not reached", bodyReaderViewForTest(t, p, target).Cursor)
			}
		})
	}
}

func dockReaderApp(t *testing.T, code *stdreader.State, diff *stdreader.DiffState, source bool) *App {
	a, _, p := operationFixture(t)
	p.installPageState(p.WithPath("test.txt"))
	setBodySourceFixture(p, code)
	setBodyDiffFixture(p, diff)
	a.prefs.Layout = int(diff.Layout)
	if source {
		p.installPageState(p.WithPreview(1))
	}
	return a
}
