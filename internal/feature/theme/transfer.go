package theme

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
	"xggit/internal/themeedit"
)

// ImportRequest is the arguments of theme.import. Without a path the user is
// asked for the file.
type ImportRequest struct {
	Path  string `json:"path,omitempty"`
	Token string `json:"projectionToken,omitempty"`
}

// importer opens a theme from a file in the editor. Nothing is saved, and it
// ends when the editor or the settings change meanwhile.
type importer struct {
	h          Host
	path       string
	identity   string
	generation uint64
	before     Summary
	original   themeedit.State
	palettes   map[string]themeedit.Palette
}

func prepareImport(h Host, args ImportRequest) (feature.Intent[Host], error) {
	if err := transferable(h, importCommand); err != nil {
		return nil, err
	}
	if args.Path != "" && !filepath.IsAbs(args.Path) {
		return nil, fmt.Errorf("导入路径须为绝对路径")
	}
	c := h.Themes()
	if err := c.checkToken(h, args.Token); err != nil {
		return nil, err
	}
	return &importer{h: h, path: args.Path, identity: c.identity(h), generation: h.Files().Slot().Seq + 1, before: c.now(h).summary(h), original: c.State.editor, palettes: palettes(h)}, nil
}

func (v *importer) Start(Host) (feature.Start, error) {
	return feature.Start{Target: cmdkernel.Target{Facts: facts(v.before), Path: v.path}, Guard: v.fence(), Release: func() {
		v.original, v.palettes, v.path = themeedit.State{}, nil, ""
	}}, nil
}

func (v *importer) fence() cmdkernel.Guard {
	return cmdkernel.Guard{Requests: []cmdkernel.RequestFence{{Lane: "theme-import", Generation: v.generation}}}
}

func (v *importer) TaskGuard(generation uint64) cmdkernel.Guard {
	if v.h.Closing() || generation != v.generation || v.h.Files().Slot().Seq != generation || v.h.Themes().identity(v.h) != v.identity {
		return feature.Gone()
	}
	return v.fence()
}

func (v *importer) Apply(h Host, e *cmdexec.Execution) error {
	files := h.Files()
	if slot := files.Slot(); h.Closing() || slot.Busy || slot.Seq+1 != v.generation || h.Themes().identity(h) != v.identity {
		return errChanged
	}
	path, original, palettes, open, choose := v.path, v.original, v.palettes, v.before.SettingsVisible, files.Choose()
	h.CommandWork().Worker(e, files.Slot())(feature.Work{Name: "import-theme", Do: func(ctx context.Context) (func(feature.Answer), error) {
		if path == "" {
			var err error
			if path, err = choose(); err != nil {
				return nil, err
			}
			if path == "" {
				return nil, context.Canceled
			}
		}
		data, err := readFile(ctx, path)
		if err != nil {
			return nil, err
		}
		t, err := themeedit.Decode(data, palettes)
		if err != nil {
			return nil, err
		}
		editor, err := themeedit.Imported(original, t, palettes[t.Base], open)
		if err != nil {
			return nil, err
		}
		file := Summary{FilePath: path, FileBytes: len(data), FileKey: fmt.Sprintf("%x", sha256.Sum256(data))}
		return func(answer feature.Answer) { v.publish(answer, editor, file) }, nil
	}})
	return nil
}

func (v *importer) publish(answer feature.Answer, editor themeedit.State, file Summary) {
	h, c := v.h, v.h.Themes()
	next := c.now(h)
	next.state = next.state.with(editor, true).scrolledUp()
	if next.form.Open {
		next.form.Open = false
		next.form.Session++
	}
	after := next.summary(h)
	after.FilePath, after.FileBytes, after.FileKey = file.FilePath, file.FileBytes, file.FileKey
	effects := applied("theme.imported", v.before, after)
	effects[0].After.Path = file.FilePath
	if answer.Commit(effects, func() { c.install(h, next) }) == nil {
		h.Repaint()
	}
}

// readFile reads a theme. It looks at what it has opened, because the path can
// name something else a moment later.
func readFile(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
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
	return data, ctx.Err()
}

// ExportRequest is the arguments of theme.export: one of the user's themes, or
// the draft.
type ExportRequest struct {
	Target string `json:"target,omitempty"`
	Path   string `json:"path,omitempty"`
	Token  string `json:"projectionToken,omitempty"`
}

func prepareExport(h Host, args ExportRequest) (feature.Export, error) {
	if err := transferable(h, exportCommand); err != nil {
		return feature.Export{}, err
	}
	c := h.Themes()
	if err := c.checkToken(h, args.Token); err != nil {
		return feature.Export{}, err
	}
	t := c.State.editor.Draft
	if args.Target != "" {
		var ok bool
		if t, ok = Own(h.Settings().Own(), args.Target); !ok {
			return feature.Export{}, fmt.Errorf("主题不存在")
		}
	} else if !c.State.Open() {
		return feature.Export{}, fmt.Errorf("请先打开主题编辑器")
	}
	data, err := themeedit.Encode(t, palettes(h)[t.Base])
	if err != nil {
		return feature.Export{}, err
	}
	return feature.Export{
		Name: "xggit-theme.json", Destination: args.Path,
		Summary: feature.ExportSummary{Kind: "theme", Mode: "definition", Format: "json", Count: 1, Revision: cmdkernel.Key(themeedit.Clone(t))},
		Write: func(_ context.Context, out io.Writer) error {
			_, err := out.Write(data)
			return err
		},
	}, nil
}

func transferable(h Host, command string) error {
	if reason := unavailable(h, feature.Question{Command: command}); reason != "" {
		return errors.New(reason)
	}
	if !h.Files().Windowed() {
		return fmt.Errorf("此命令需要应用窗口")
	}
	return nil
}
