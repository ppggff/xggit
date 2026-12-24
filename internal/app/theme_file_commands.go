package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"github.com/egoist/mygo"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/themeedit"
)

type themeImportIntent struct {
	path, key  string
	generation uint64
	before     themeEditSummary
	original   themeEditorState
	palettes   map[string]themeedit.Palette
}

func themeImportOf(e *cmdexec.Execution) *themeImportIntent {
	return cmdexec.ValueOf[themeImportIntent](e)
}

func themeFileCommand(id string) bool { return id == "theme.import" || id == "theme.export" }

func (a *App) themeFileDisabled(id string) string {
	if a.closing {
		return "应用正在关闭"
	}
	if a.chooseJob.Busy || a.exportJob.Busy {
		return "请等待文件对话框结束"
	}
	if id == "theme.import" && a.git.mode == "settings" && a.git.job.Busy {
		return "请等待设置探测完成"
	}
	return ""
}

// The imported document is application-owned, independent of foreground Git
// pages. Draft/settings changes revoke its original destination session.
func (a *App) themeImportIdentity() string {
	return cmdkernel.Key(struct {
		Run, Prefs string
		Fact       themeEditSummary
	}{a.commandRun(), cmdkernel.Key(a.prefs), a.themeEditFact()})
}

func (a *App) resolveThemeImport(args cmdexec.Args) (*themeImportIntent, error) {
	if reason := a.themeFileDisabled("theme.import"); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	if args.Path != "" && !filepath.IsAbs(args.Path) {
		return nil, fmt.Errorf("导入路径须为绝对路径")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.draftFormState("theme", "").Token {
		return nil, fmt.Errorf("主题草稿已变化，请重新查询")
	}
	return &themeImportIntent{path: args.Path, key: a.themeImportIdentity(), generation: a.chooseJob.Seq + 1, before: a.themeEditFact(), original: themeedit.CloneState(a.themeEditor), palettes: a.themeEditEnvironment().Palettes}, nil
}

func (a *App) themeImportGuard(v *themeImportIntent) cmdkernel.Guard {
	if v == nil || a.closing || a.chooseJob.Seq != v.generation || a.themeImportJob != v.generation || a.themeImportIdentity() != v.key {
		return cmdkernel.Guard{}
	}
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "theme-import", Generation: v.generation}}}
}

func (a *App) newThemeImportExecution(result cmdexec.Result, v *themeImportIntent) (*cmdexec.Execution, error) {
	g := cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "theme-import", Generation: v.generation}}}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Target: cmdkernel.Target{Facts: cmdkernel.Facts{themeFact.Of(&v.before)}, Path: v.path}, Guard: g})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	k.OnTerminal = func() { v.original = themeEditorState{}; v.palettes = nil; v.path = "" }
	return e, nil
}

func (a *App) applyThemeImport(e *cmdexec.Execution) error {
	v := themeImportOf(e)
	if a.closing || a.chooseJob.Busy || a.chooseJob.Seq+1 != v.generation || a.themeImportIdentity() != v.key {
		return fmt.Errorf("主题编辑会话已变化，请重新查询")
	}
	path, original, palettes := v.path, v.original, v.palettes
	settingsOpen := v.before.SettingsVisible
	opts := mygo.OpenDialogOptions{Parent: a.win, Title: a.tr("导入主题"), Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}}}
	open := mygo.Dialog.Open
	if a.themeOpen != nil {
		open = a.themeOpen
	}
	a.themeImportJob = v.generation
	a.fileTask(&a.chooseJob, "import-theme", func(ctx context.Context) (func(), error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if path == "" {
			paths, err := open(opts)
			if err != nil {
				return nil, err
			}
			if len(paths) == 0 {
				return nil, context.Canceled
			}
			path = paths[0]
		}
		data, err := readThemeFile(ctx, path)
		if err != nil {
			return nil, err
		}
		t, err := themeedit.Decode(data, palettes)
		if err != nil {
			return nil, err
		}
		editor, err := themeedit.Imported(original, t, palettes[t.Base], settingsOpen)
		if err != nil {
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		key := fmt.Sprintf("%x", sha256.Sum256(data))
		return func() { a.commitThemeImport(e, editor, path, len(data), key) }, nil
	})
	return nil
}

func readThemeFile(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Open first and inspect that descriptor, so path replacement cannot change
	// the file being validated/read. Reject non-regular resources before reading.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("主题必须是普通文件")
	}
	data, err := io.ReadAll(io.LimitReader(f, themeedit.MaxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	return data, nil
}

func (a *App) commitThemeImport(e *cmdexec.Execution, editor themeEditorState, path string, size int, key string) {
	v, task := themeImportOf(e), a.commands.activeTask
	if task == nil || task.Execution != e {
		return
	}
	after := v.before
	after.EditorKey, after.DraftID, after.Role, after.Color = cmdkernel.Key(editor), editor.Draft.ID, editor.Role, editor.Draft.Colors[editor.Role]
	after.Open, after.Preview, after.SettingsVisible, after.Colors = true, true, false, len(editor.Draft.Colors)
	after.Revision++
	if v.before.SettingsVisible {
		after.SettingsSession++
	}
	after.ScrollX, after.ScrollY = 0, 0
	after.FilePath, after.FileBytes, after.FileKey = path, size, key
	err := task.Kernel.Commit(a.themeImportGuard(v), []cmdkernel.Effect{{Kind: "theme.imported", Before: cmdkernel.Target{Facts: cmdkernel.Facts{themeFact.Of(&v.before)}}, After: cmdkernel.Target{Facts: cmdkernel.Facts{themeFact.Of(&after)}, Path: path}}}, func() cmdkernel.StateToken {
		a.themeInputSession++
		a.themeEditor, a.themeImportEpoch = editor, after.Revision
		a.settings, a.settingsSession = false, after.SettingsSession
		a.themeEditorScroll.X, a.themeEditorScroll.Y = 0, 0
		a.themeEditorScroll.Version++
		a.themeFocusHex = 0
		a.themeNotice = ""
		return a.uiStateToken()
	})
	if err != nil {
		a.commandContentFailure(err)
		return
	}
	a.refreshTheme()
}

func (a *App) resolveThemeExport(args cmdexec.Args) (*fileExportIntent, error) {
	if reason := a.themeFileDisabled("theme.export"); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	if a.win == nil && a.uiPost == nil {
		return nil, fmt.Errorf("此命令需要应用窗口")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != a.draftFormState("theme", "").Token {
		return nil, fmt.Errorf("主题草稿已变化，请重新查询")
	}
	t := cloneTheme(a.themeEditor.Draft)
	if args.Target != "" {
		var ok bool
		t, ok = a.savedTheme(args.Target)
		if !ok {
			return nil, fmt.Errorf("主题不存在")
		}
	} else if !a.themeEditor.Open {
		return nil, fmt.Errorf("请先打开主题编辑器")
	}
	data, err := themeedit.Encode(t, a.themeEditEnvironment().Palettes[t.Base])
	if err != nil {
		return nil, err
	}
	if args.Path != "" {
		if !filepath.IsAbs(args.Path) {
			return nil, fmt.Errorf("导出路径须为绝对路径")
		}
		if _, err := os.Lstat(args.Path); err == nil {
			return nil, fmt.Errorf("导出文件已存在，请使用保存对话框确认替换")
		} else if !os.IsNotExist(err) {
			return nil, err
		}
	}
	meta := &feature.ExportSummary{Kind: "theme", Mode: "definition", Format: "json", Count: 1, Revision: cmdkernel.Key(t)}
	return &fileExportIntent{generation: a.exportJob.Seq + 1, name: "xggit-theme.json", destination: args.Path, handoff: &exportHandoff{}, target: cmdkernel.Target{Facts: cmdkernel.Facts{feature.ExportFact.Of(meta)}}, produce: func(context.Context) ([]byte, error) { return data, nil }}, nil
}
