package app

import (
	"encoding/json"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/themeui"
	"xggit/internal/themeview"
)

func TestThemeUIActualSaveAndFailureKeepDraftAndAppliedSeparate(t *testing.T) {
	for _, failure := range []bool{false, true} {
		t.Run(map[bool]string{false: "save", true: "failure"}[failure], func(t *testing.T) {
			a, _, _ := operationFixture(t)
			themeRun(t, a, "theme.editor", cmdexec.Args{Target: "macos-dark"})
			tt := ui.NewTester(a.themeEditorView, 1000, 900)
			if err := tt.Click("主题名称"); err != nil {
				t.Fatal(err)
			}
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type("UI saved theme")
			if err := tt.Click("颜色值"); err != nil {
				t.Fatal(err)
			}
			tt.Key(ui.Cmd, ui.KeyA)
			tt.Type("#123456")
			role := a.themeEditor.Role
			before := cmdkernel.Key(a.prefs)
			if failure {
				if err := os.MkdirAll(prefPath(), 0700); err != nil {
					t.Fatal(err)
				}
			}
			if err := tt.Click("保存并应用"); err != nil {
				t.Fatal(err)
			}
			r, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
			if failure {
				if r.Status != "failed" || !a.themeEditor.Open || cmdkernel.Key(a.prefs) != before || a.themeEditor.Hex != "#123456" || a.themeEditorSnapshot().Error == "" || len(presentationFacts(r, "theme.state.applied")) != 0 {
					t.Fatal("save failure changed applied theme or lost draft", r.Status, r.Error, a.error)
				}
			} else {
				if r.Status != "completed" || a.themeEditor.Open || a.prefs.CustomThemes[a.prefs.Theme].Name != "UI saved theme" || a.prefs.CustomThemes[a.prefs.Theme].Colors[role] != "#123456" || len(presentationFacts(r, "theme.state.applied")) != 1 {
					t.Fatal("actual UI save missing persisted palette", r.Status, r.Error, a.error)
				}
				b := &App{}
				b.load()
				if !reflect.DeepEqual(b.prefs.CustomThemes, a.prefs.CustomThemes) || b.prefs.Theme != a.prefs.Theme {
					t.Fatal("restart lost applied theme")
				}
			}
		})
	}
}

func TestThemeUIMenuCannotAdoptReplacementDraftAndNewMenuWorks(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Args{})
	tt := ui.NewTester(a.themeEditorView, 1000, 900)
	if err := tt.Click("主题"); err != nil {
		t.Fatal(err)
	}
	themeRun(t, a, "theme.duplicate", cmdexec.Args{Target: "ocean"})
	before, roots := a.themeEditorSnapshot(), len(a.commands.order)
	_ = tt.ChooseMenuItem("Gitweb 浅色")
	tt.Frame()
	if !reflect.DeepEqual(a.themeEditorSnapshot(), before) || len(a.commands.order) != roots {
		t.Fatal("old theme menu replaced new draft", a.error)
	}
	if err := tt.Click("主题"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Gitweb 浅色"); err != nil {
		t.Fatal(err)
	}
	if a.themeEditor.Draft.Base != "gitweb" {
		t.Fatal("fresh theme menu lost formal duplicate", a.error)
	}
}

func TestThemeUIReadingAndInvalidDraftRestoreWithoutReplay(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Args{})
	a.resume = &workspaceRuntime{inputs: map[string]inputPosition{}}
	tt := ui.NewTester(a.themeEditorView, 900, 600)
	if err := tt.Click("颜色值"); err != nil {
		t.Fatal(err)
	}
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("#12")
	if rect, ok := tt.Find("ui.Background"); ok {
		tt.Scroll(rect.X+20, rect.Y+8, 0, 160)
		tt.Frame()
	}
	raw, err := a.workspaceSnapshot()
	if err != nil {
		t.Fatal(err)
	}
	var saved workspaceState
	if err = json.Unmarshal(raw, &saved); err != nil {
		t.Fatal(err)
	}
	b := &App{prefs: a.prefs, resume: &workspaceRuntime{panels: &saved.Panels}}
	b.restorePanels()
	roots := len(b.commands.order)
	_ = ui.NewTester(b.themeEditorView, 900, 600)
	if b.themeEditor.Hex != "#12" || b.themeEditor.Draft.Colors[b.themeEditor.Role] == "#12" || len(b.commands.order) != roots || b.themeFocusHex != 0 || b.chooseJob.Busy || b.exportJob.Busy {
		t.Fatal("restoration submitted raw color or replayed operation", b.error)
	}
	var frame themeFrame
	_ = ui.NewTester(func(c *ui.Context) { frame = a.themeProjection(c) }, 900, 600)
	v := frame.model.Values()
	themeRun(t, a, "theme.duplicate", cmdexec.Args{Target: "ocean"})
	if err := a.consumeThemeReport(frame, themeui.Report{Reading: v.Reading, Actions: []themeui.Action{{Kind: themeview.Edit, Scene: v.Scene, Token: v.Token, Name: "hex", Value: "#ffffff", Source: "button"}}}); err == nil {
		t.Fatal("old UI frame changed replacement draft")
	}
}

func TestThemeUIImportExportMenusUseActualOwnedTasks(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Args{})
	_, wait := gitSettingQueue(t, a)
	path := filepath.Join(t.TempDir(), "theme.json")
	a.exportSave = func(_ mygo.SaveDialogOptions) (string, error) { return path, nil }
	tt := ui.NewTester(a.themeEditorView, 1000, 900)
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("导出"); err != nil {
		t.Fatal(err)
	}
	id := a.commands.order[len(a.commands.order)-1]
	if r := wait(id); r.Status != "completed" || len(presentationFacts(r, "file.exported")) != 1 {
		t.Fatal("theme export menu", r.Status, r.Error, a.error)
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		t.Fatal("no actual export", err)
	}
	a.themeOpen = func(_ mygo.OpenDialogOptions) ([]string, error) { return []string{path}, nil }
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("导入"); err != nil {
		t.Fatal(err)
	}
	id = a.commands.order[len(a.commands.order)-1]
	if r := wait(id); r.Status != "completed" || len(presentationFacts(r, "theme.imported")) != 1 || !a.themeEditor.Preview || len(a.prefs.CustomThemes) != 0 {
		t.Fatal("theme import menu did not keep preview separate", r.Status, r.Error, a.error)
	}
}

func TestThemeUIConsumedFocusDoesNotReplayAfterFilterScrollReset(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Args{})
	tt := ui.NewTester(a.themeEditorView, 1000, 900)
	if err := tt.Click("ui.Background"); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused("颜色值") {
		t.Fatal("role selection did not consume focus")
	}
	if err := tt.Click("搜索颜色"); err != nil {
		t.Fatal(err)
	}
	tt.Type("status")
	tt.Frame()
	tt.Type(".added")
	tt.Frame()
	if !tt.Focused("搜索颜色") || a.themeEditor.Query != "status.added" {
		t.Fatal("scroll reset replayed consumed focus", a.themeEditor.Query, a.error)
	}
}

func TestThemeUIColorPickerPublishesAndOldPopupCannotChangeNewDraft(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Args{})
	tt := ui.NewTester(a.themeEditorView, 1000, 900)
	if err := tt.Click("ui.Background color"); err != nil {
		t.Fatal(err)
	}
	roots := len(a.commands.order)
	if err := tt.Click("Green"); err != nil {
		t.Fatal(err)
	}
	if a.themeEditor.Draft.Colors["ui.Background"] != "#22c55e" || len(a.commands.order) != roots+1 {
		t.Fatal("native picker did not publish actual color", a.themeEditor.Draft.Colors["ui.Background"], a.error)
	}
	r, _ := a.UICommandResult(a.commands.order[len(a.commands.order)-1])
	if r.CommandID != "theme.draft" || len(presentationFacts(r, "theme.draft.applied")) != 1 {
		t.Fatal("picker bypassed formal draft", r.Status, r.Error)
	}
	if !tt.HasText("Red") {
		t.Fatal("publishing picker color unexpectedly closed gesture")
	}
	themeRun(t, a, "theme.duplicate", cmdexec.Args{Target: "ocean"})
	before := a.themeEditorSnapshot()
	roots = len(a.commands.order)
	_ = tt.Click("Red")
	tt.Frame()
	if len(a.commands.order) != roots || !reflect.DeepEqual(before, a.themeEditorSnapshot()) {
		t.Fatal("old popup changed replacement draft", a.error)
	}
}

func TestThemeUIActualImportCancelRejectsQueuedResult(t *testing.T) {
	a, _, _ := operationFixture(t)
	themeRun(t, a, "theme.editor", cmdexec.Args{})
	queue, wait := gitSettingQueue(t, a)
	path := filepath.Join(t.TempDir(), "import.json")
	data, err := json.Marshal(a.themeEditor.Draft)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	a.themeOpen = func(_ mygo.OpenDialogOptions) ([]string, error) { return []string{path}, nil }
	tt := ui.NewTester(a.themeEditorView, 1000, 900)
	if err := tt.Click("更多"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("导入"); err != nil {
		t.Fatal(err)
	}
	id := a.commands.order[len(a.commands.order)-1]
	late := commandRecordCallback(t, queue)
	if !a.chooseJob.Busy {
		t.Fatal("import already settled before owner callback")
	}
	before := a.themeEditorSnapshot()
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if !a.themeEditor.Open || a.chooseJob.Busy {
		t.Fatal("cancel job closed editor or retained task", a.error)
	}
	late()
	r := wait(id)
	if r.Status != "canceled" || len(presentationFacts(r, "theme.imported")) != 0 || !reflect.DeepEqual(before, a.themeEditorSnapshot()) {
		t.Fatal("canceled UI import installed queued result", r.Status, r.Error, a.error)
	}
}
