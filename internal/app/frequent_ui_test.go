package app

import (
	"encoding/json"
	"fmt"
	"image/color"
	"math"
	"os"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/colors"
	"xggit/internal/stdreader"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// Exercise actual command workers and frame-owned focus at the same sizes and
// locales as the layout checks; isolated model tests miss their interaction.
func TestFrequentUIKeyboardFlowMatrix(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		for _, theme := range []string{"accent-light", "accent-dark"} {
			for _, width := range []int{640, 757, 1100} {
				t.Run(fmt.Sprintf("%s/%s/%d", locale, theme, width), func(t *testing.T) {
					t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
					t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
					a, history, wait := readingFixture(t)
					a.loadWorkspace()
					t.Cleanup(func() { a.resume.store.Close() })
					a.prefs.Language, a.prefs.Theme = locale, theme
					a.refreshTheme()
					tt := ui.NewTester(a.view, width, 480)
					tt.SetLocale(locale)
					tt.SetTitleBar(ui.TitleBar{Left: 69, Height: 32})
					settleKeyboard(tt)
					before := viewerFingerprint(t, history.repo.Path)
					focus := func(region string, mods ui.Modifiers, key ui.Key) {
						t.Helper()
						tt.Key(mods, key)
						settleKeyboard(tt)
						if got := a.UIState().Focus; got.Region != region || got.PendingKey != "" || got.Error != "" {
							t.Fatalf("focus %s: %+v", region, got)
						}
					}
					focus("history", ui.Cmd, ui.Key2)
					focus("history-search", ui.Cmd, ui.KeyF)
					tt.Key(ui.Cmd, ui.KeyA)
					tt.Type("history draft 未提交")
					settleKeyboard(tt)
					if history.timeline.Draft().Text() != "history draft 未提交" || history.timeline.Query().Text != "Second" || history.primaryJob.Busy {
						t.Fatal("typing submitted history query or lost draft")
					}
					focus("file-filter", ui.Cmd|ui.Shift, ui.KeyF)
					tt.Type("no matching file")
					settleKeyboard(tt)
					if err := tt.Click(a.tr("清除文件过滤")); err != nil {
						t.Fatal(err)
					}
					settleKeyboard(tt)
					if history.files.Options().Filter() != "" || history.timeline.Draft().Text() != "history draft 未提交" {
						t.Fatal("clearing files changed history draft")
					}
					readRun(t, a, wait, "file.select", fileSelectionInput{Path: "other.txt"})
					settleKeyboard(tt)
					for _, label := range []string{"历史搜索", "刷新", "文件操作", "应用菜单"} {
						r, ok := tt.Find(a.tr(label))
						if !ok || r.W < 12 || r.H < 12 || r.X < 0 || r.Y < 0 || r.X+r.W > float32(width)+1 || r.Y+r.H > 480 {
							t.Fatalf("%s unreachable: %v found=%v", label, r, ok)
						}
					}
					focus("content", ui.Cmd, ui.Key4)
					tt.Key(ui.Cmd, ui.KeyF)
					settleKeyboard(tt)
					if r, ok := tt.Find(a.tr("查找文本")); !ok || r.W < 60 || r.X < 0 || r.X+r.W > float32(width) {
						t.Fatalf("file find input clipped: %v found=%v", r, ok)
					}
					if a.UIState().Focus.Region != "content" {
						t.Fatal("editor find escaped into history search")
					}
					tt.Key(0, ui.KeyEscape)
					readRun(t, a, wait, "file.blame", tabExample{Path: "other.txt", Revision: history.Comparison().New})
					settleKeyboard(tt)
					blame := a.current().current()
					focus("blame", ui.Cmd, ui.Key2)
					readRun(t, a, wait, "blame.select", searchExample{Line: "1"})
					readRun(t, a, wait, "blame.open", cmdexec.Empty{})
					settleKeyboard(tt)
					readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
					settleKeyboard(tt)
					if a.current().current() != blame || blame.blame.SelectedLine() != 1 {
						t.Fatal("blame return lost page or line")
					}
					readRun(t, a, wait, "code.search", historyExample{Query: cmdexec.Text("new")})
					settleKeyboard(tt)
					search := a.current().current()
					focus("search-results", ui.Cmd, ui.Key2)
					readRun(t, a, wait, "search.select", searchExample{Path: "other.txt", Line: "1"})
					focus("search-input", ui.Cmd, ui.KeyF)
					tt.Key(ui.Cmd, ui.KeyA)
					tt.Type("search draft 未提交")
					settleKeyboard(tt)
					readRun(t, a, wait, "search.open", cmdexec.Empty{})
					settleKeyboard(tt)
					readRun(t, a, wait, "navigation.back", cmdexec.Empty{})
					settleKeyboard(tt)
					if a.current().current() != search || search.timeline.Draft().Text() != "search draft 未提交" || search.search.Query().Text != "new" {
						t.Fatal("search return mixed draft with applied results")
					}
					readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
					readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
					settleKeyboard(tt)
					if !tt.Focused(a.tr("路径 fuzzy 查询")) {
						t.Fatal("picker query not focused after load")
					}
					tt.Type("README")
					settleKeyboard(tt)
					if versionWindow(a).Selected != "README.md" {
						t.Fatal("picker fuzzy did not select matching path")
					}
					tt.Key(ui.Cmd|ui.Shift, ui.KeyK)
					settleKeyboard(tt)
					if !a.commandPanel.Open() || tt.Focused(a.tr("路径 fuzzy 查询")) {
						t.Fatal("picker retained focus through command panel")
					}
					tt.Key(0, ui.KeyEscape)
					settleKeyboard(tt)
					if a.commandPanel.Open() || !versionWindow(a).Open {
						t.Fatal("Esc closed both layers or left command panel open")
					}
					if !tt.Focused(a.tr("路径 fuzzy 查询")) {
						t.Fatal("command panel close did not return to picker query")
					}
					tt.Key(0, ui.KeyEscape)
					settleKeyboard(tt)
					if versionWindow(a).Open || a.current().current() != search {
						t.Fatal("picker close changed reading page")
					}
					focus("search-input", ui.Cmd, ui.KeyF)
					encoded, err := a.workspaceSnapshot()
					if err != nil {
						t.Fatal(err)
					}
					var saved workspaceState
					if err = json.Unmarshal(encoded, &saved); err != nil || saved.Focus != pageFocusKey(search, "query") {
						t.Fatal("reading focus not saved", err, saved.Focus)
					}
					if !reflect.DeepEqual(before, viewerFingerprint(t, history.repo.Path)) {
						t.Fatal("reading flow modified repository")
					}
				})
			}
		}
	}
}

// A visible hit rectangle is insufficient: Diff separators used to paint over
// the first row. Check the actual field border in the docked frame as well.
func TestReadingFindFieldPaintsAboveHunkHeader(t *testing.T) {
	for _, layout := range []editor.DiffLayout{editor.DiffSplit, editor.DiffUnified} {
		t.Run(fmt.Sprint(layout), func(t *testing.T) {
			a, p := dynamicFixture(t, layout)
			var theme *ui.Theme
			tt := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(colors.Theme("accent-light"))
				theme = c.Theme()
				renderFileBodyTextFixture(t, c, a, p, nil)
			}, 410, 200)
			themeRun(t, a, "reader.control", readerInput{Scope: "page", Target: "new", Mode: "find.open"})
			settleKeyboard(tt)
			tt.Type("new")
			settleKeyboard(tt)
			r, ok := tt.Find("查找文本")
			if !ok || r.W < 60 {
				t.Fatal("missing visible field", r)
			}
			pixel := color.RGBAModel.Convert(tt.Image().At(int(math.Ceil(float64(r.X))), int(r.Y+r.H/2))).(color.RGBA)
			if !tt.Focused("查找文本") {
				t.Fatal("opening the native find bar did not focus its field")
			}
			// A focused native TextInput paints its border in Accent. Before
			// the focus-only adapter it stayed unfocused, hiding this behavior.
			want := theme.Accent
			if pixel.R != want.R || pixel.G != want.G || pixel.B != want.B {
				t.Fatalf("find field painted over: pixel=%v want border=%v rect=%v", pixel, want, r)
			}
		})
	}
}

func TestReadingOverlayIdentityAcrossSidesAndFiles(t *testing.T) {
	for _, kind := range []string{"find", "goto"} {
		t.Run(kind, func(t *testing.T) {
			a, _, p, tt := keyboardFixture(t)
			state := stdreader.DiffReadingState{}
			for i := range state.Sides {
				state.Sides[i].FindOpen = kind == "find"
				state.Sides[i].GoToOpen = kind == "goto"
				state.Sides[i].Find = fmt.Sprint(i + 1)
				state.Sides[i].GoToText = fmt.Sprint(i + 1)
			}
			restoreBodyDiffFixture(p, state)
			p.bodyViewport = p.bodyViewport.Place(false)
			key := pageFocusKey(p, "diff")
			var ids []uint64
			tt = ui.NewTester(func(c *ui.Context) {
				a.view(c)
				ids = a.keyboardUI.OverlayIDs(key)
			}, 1100, 800)
			settleKeyboard(tt)
			if len(ids) != 2 {
				t.Fatal("both panes not built", len(ids))
			}
			rightID := ids[1]
			mode := "find.open"
			if kind == "goto" {
				mode = "goto"
			}
			themeRun(t, a, "reader.control", readerInput{Scope: "page", Target: "new", Mode: mode})
			settleKeyboard(tt)
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type("2")
			settleKeyboard(tt)
			state = p.fileBodyReadingValue().Diff
			state.Sides[0].FindOpen, state.Sides[0].GoToOpen = false, false
			restoreBodyDiffFixture(p, state)
			p.bodyViewport = p.bodyViewport.Place(false)
			settleKeyboard(tt)
			if len(ids) != 1 || ids[0] != rightID || a.UIState().Focus.Region != "content" {
				t.Fatalf("closing old side replaced the new-side input identity/focus: ids=%v right=%d focus=%+v", ids, rightID, a.UIState().Focus)
			}
			tt.Type("3")
			settleKeyboard(tt)
			text := func() string {
				side := p.fileBodyReadingValue().Diff.Sides[1]
				if kind == "find" {
					return side.Find
				}
				return side.GoToText
			}
			if text() != "23" {
				t.Fatal("new-side caret/input lost after closing old side", text())
			}
			// A new file installs new editors at the same layout coordinates.
			// Undo in its field must never bring back the previous file's text.
			setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer("one\ntwo\n"), New: editor.NewBuffer("one\nthree\n")}})
			fresh := stdreader.DiffReadingState{}
			fresh.Sides[1].FindOpen, fresh.Sides[1].GoToOpen = kind == "find", kind == "goto"
			fresh.Sides[1].Find, fresh.Sides[1].GoToText = "fresh", "1"
			restoreBodyDiffFixture(p, fresh)
			installFileBodyFixture(p)
			settleKeyboard(tt)
			if len(ids) != 1 || ids[0] == rightID {
				t.Fatal("new file reused previous input identity")
			}
			themeRun(t, a, "reader.control", readerInput{Scope: "page", Target: "new", Mode: mode})
			settleKeyboard(tt)
			tt.Key(ui.Cmd, ui.KeyZ)
			settleKeyboard(tt)
			if text() == "23" {
				t.Fatal("undo restored another file's query")
			}
		})
	}
}

func TestReadingBarsOptionsNavigationAndRestore(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		for _, mode := range []string{"source", "split", "unified"} {
			t.Run(locale+"/"+mode, func(t *testing.T) {
				a, _, p, tt := keyboardFixture(t)
				a.prefs.Language, a.prefs.Theme = locale, "accent-dark"
				a.refreshTheme()
				tt.SetLocale(locale)
				tt.SetSize(640, 480)
				body := "cat Cat\ncat dog\n"
				setBodySourceFixture(p, textCode(p.CurrentPath(), []byte(body)))
				setBodyDiffFixture(p, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer(body), New: editor.NewBuffer(body)}})
				if mode == "source" {
					p.installPageState(p.WithPreview(1))
				} else if mode == "unified" {
					a.prefs.Layout = 1
				}
				installFileBodyFixture(p)
				settleKeyboard(tt)
				themeRun(t, a, "ui.focus", panelExample{Target: "content"})
				settleKeyboard(tt)
				tt.Key(ui.Cmd, ui.KeyF)
				settleKeyboard(tt)
				tt.Type("cat")
				settleKeyboard(tt)
				reading := func() stdreader.ReadingState {
					if mode == "source" {
						return p.fileBodyReadingValue().Code
					}
					return p.fileBodyReadingValue().Diff.Sides[int(bodySideForTest(a, p))]
				}
				for _, label := range []string{"查找文本", "关闭文件内查找", "区分大小写", "全词匹配", "正则表达式", "仅选中范围", "上一个匹配", "下一个匹配"} {
					r, ok := tt.Find(a.tr(label))
					if !ok || r.W < 12 || r.H < 12 || r.X < 0 || r.Y < 0 || r.X+r.W > 640 || r.Y+r.H > 480 {
						t.Fatalf("%s clipped: %v found=%v error=%s focus=%+v preview=%d delivery=%+v focusRequest=%+v coreFind=%+v", label, r, ok, a.error, a.UIState().Focus, p.Preview(), p.bodyViewport.Delivery(), a.readerFocus, p.fileBodyReadingValue().Code)
					}
				}
				if err := tt.Click(a.tr("区分大小写")); err != nil {
					t.Fatal(err)
				}
				settleKeyboard(tt)
				if !reading().CaseSensitive || !tt.Focused(a.tr("查找文本")) {
					t.Fatal("toggle lost search state or input focus")
				}
				oldSelection := reading().Selections
				if err := tt.Click(a.tr("下一个匹配")); err != nil {
					t.Fatal(err)
				}
				settleKeyboard(tt)
				if reflect.DeepEqual(oldSelection, reading().Selections) || !tt.Focused(a.tr("查找文本")) {
					t.Fatal("navigation did not move selection or stole focus")
				}
				encoded, err := json.Marshal(capturePage(p))
				if err != nil {
					t.Fatal(err)
				}
				var saved savedPage
				if err = json.Unmarshal(encoded, &saved); err != nil {
					t.Fatal(err)
				}
				q := newPage(p.repo, "history", "history")
				applyPageInputs(q, saved)
				setBodySourceFixture(q, textCode(q.CurrentPath(), []byte(body)))
				setBodyDiffFixture(q, &stdreader.DiffState{DiffState: editor.DiffState{Old: editor.NewBuffer(body), New: editor.NewBuffer(body)}})
				a.prefs.Layout = int(editor.DiffLayout(a.prefs.Layout))
				restoreReadingPreview(q)
				restored := q.fileBodyReadingValue().Code
				if mode != "source" {
					restored = q.fileBodyReadingValue().Diff.Sides[int(bodySideForTest(a, q))]
				}
				if restored.Find != "cat" || !restored.FindOpen || !restored.CaseSensitive || !reflect.DeepEqual(restored.Selections, reading().Selections) {
					t.Fatal("restoring changed query/options or replayed navigation", restored)
				}
				tt.Key(0, ui.KeyEscape)
				settleKeyboard(tt)
				if reading().FindOpen {
					t.Fatal("Esc did not close finder")
				}
				tt.Key(ui.Ctrl, ui.KeyG)
				settleKeyboard(tt)
				if r, ok := tt.Find(a.tr("跳转到行")); !ok || r.W < 60 || r.X < 0 || r.X+r.W > 640 {
					t.Fatalf("go-to-line input clipped: %v found=%v", r, ok)
				}
				tt.Type("2")
				tt.Key(0, ui.KeyEnter)
				settleKeyboard(tt)
				if reading().GoToOpen || len(reading().Selections) != 1 || reading().Selections[0].Head != len("cat Cat\n") {
					t.Fatal("go-to-line did not use source coordinates", reading())
				}
			})
		}
	}
}

func TestVersionFilesShortWindowLayoutMatrix(t *testing.T) {
	for _, locale := range []string{"zh-Hans", "en"} {
		for _, theme := range []string{"accent-light", "accent-dark"} {
			for _, height := range []int{380, 650} {
				t.Run(fmt.Sprintf("%s/%s/%d", locale, theme, height), func(t *testing.T) {
					a, _, wait := readingFixture(t)
					a.prefs.Language, a.prefs.Theme = locale, theme
					a.refreshTheme()
					readRun(t, a, wait, "navigation.files.open", cmdexec.Empty{})
					readRun(t, a, wait, "navigation.files.load", cmdexec.Empty{})
					tt := ui.NewTester(a.view, 757, height)
					tt.SetLocale(locale)
					settleKeyboard(tt)
					for _, label := range []string{"关闭版本文件选择", "版本草稿", "路径 fuzzy 查询", "文件跳转方式", "打开"} {
						r, ok := tt.Find(a.tr(label))
						if !ok || r.W < 12 || r.H < 12 || r.X < 0 || r.Y < 0 || r.X+r.W > 757 || r.Y+r.H > float32(height) {
							t.Fatalf("%s inaccessible: %v found=%v", label, r, ok)
						}
					}
				})
			}
		}
	}
}
