package app

import (
	"context"
	"fmt"
	"strings"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/filebodyview"
	"xggit/internal/filereading"
	"xggit/internal/pagekind"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
)

// Reader targets are mounted presentations, never a pointer supplied by a
// caller. The ephemeral token changes when its document or editor is replaced.
type readerSummary struct {
	Scope, Source, Side, Identity, Mode, StateKey string
	FindOpen, GoToOpen                            bool
	LineCount                                     int
}

var readerFact = cmdkernel.NewFact[readerSummary](190, "reader")

type fileReaderIntent struct {
	model   *filereading.Model
	after   filebodyview.Reading
	failure error
}
type readerIntent struct {
	file            *fileReaderIntent
	text            *textReaderIntent
	args, mountArgs cmdexec.Args
	owner           *session
	page            *page
	guard           cmdkernel.Guard
	before, after   cmdkernel.Target
}

func readerOf(e *cmdexec.Execution) *readerIntent { return cmdexec.ValueOf[readerIntent](e) }

type readerMount struct {
	file     *filereading.Model
	text     *readingcontrol.Text
	document *commandText
	reading  stdreader.ReadingState
	lifetime string
	args     cmdexec.Args
	owner    *session
	page     *page
	identity string
}

type readerFocusRequest struct {
	Token, Kind string
	Serial      uint64
}

func readerCommand(id string) bool {
	switch id {
	case "reader.control", "content.find", "content.find.close", "content.find.move", "content.goto", "content.goto.apply", "content.goto.close", "diagnostics.find", "diagnostics.find.move", "diagnostics.find.close":
		return true
	}
	return false
}

func readerArgs(id string, args cmdexec.Args) cmdexec.Args {
	if strings.HasPrefix(id, "content.") {
		args.Scope, args.Mode = "page", strings.TrimPrefix(id, "content.")
	} else if strings.HasPrefix(id, "diagnostics.find") {
		args.Scope, args.Target, args.Mode = "diagnostic", "source", strings.TrimPrefix(id, "diagnostics.")
	}
	if args.Target == "" {
		args.Target = "source"
	}
	return args
}

func acceptsPageReader(p *page) bool {
	return contentAvailable(p) || p != nil && p.kind == pagekind.Artifact && p.hasSource()
}

func (a *App) readerSideVisible(p *page, side string) bool {
	switch side {
	case "source":
		return p.hasSource() && (p.kind == pagekind.Artifact || p.preview == 1)
	case "old", "new":
		return p.preview == 0 && p.hasDiff() && (side == "new" || a.effectiveReadingOptions(p).Layout != 1)
	}
	return false
}

func (a *App) readerMount(args cmdexec.Args) (*readerMount, error) {
	if args.Scope != "page" && args.Target != "" && args.Target != "source" {
		return nil, fmt.Errorf("此阅读区域只支持 source 文本侧")
	}
	v := &readerMount{args: args}
	switch args.Scope {
	case "page":
		s, p, err := a.commandOwnerPage(args, acceptsPageReader)
		if err != nil {
			return nil, err
		}
		v.owner, v.page = s, p
		v.file = p.body
		v.args.Repository, v.args.Page = a.repositoryCommandKey(s), p.id
		v.args.Source = cmdkernel.Key(struct {
			Path, Revision, Old, New string
			Mode, Side               int
		}{p.currentPath, p.sourceRev, p.Comparison.Old, p.Comparison.New, p.mode, p.Side})
		if args.Source != "" && args.Source != v.args.Source {
			return nil, fmt.Errorf("文件内容已变化，请重新查询")
		}
		if !a.readerSideVisible(p, args.Target) {
			if args.Target == "source" {
				return nil, fmt.Errorf("目标源码在当前视图不可用")
			}
			return nil, fmt.Errorf("目标 Diff 文本侧在当前布局不可用")
		}
		v.identity = cmdkernel.Key([]any{a.commandRun(), v.args.Scope, v.args.Repository, v.args.Page, v.args.Source, args.Target, a.fileBodyDocumentIdentity(p)})
		if args.ProjectionToken != "" && args.ProjectionToken != v.identity {
			return nil, fmt.Errorf("阅读内容已变化，请重新查询")
		}
		return v, nil
	case "diagnostic":
		d := &a.diagnostic
		if !d.open || !d.detailOpen || !d.detailLoaded {
			return nil, fmt.Errorf("请先打开日志正文")
		}
		v.text = a.diagnosticText()
		v.reading = a.diagnosticBodyReadingValue(diagnosticSectionKey(d.detailSection))
		v.args.Source = fmt.Sprintf("%s/%d/%s", d.detail.Run, d.detail.ID, d.detailSection)
		if args.Source != "" && args.Source != v.args.Source {
			return nil, fmt.Errorf("日志正文已变化，请重新查询")
		}
		v.identity = cmdkernel.Key([]any{a.commandRun(), "diagnostic", v.args.Source, d.detailEpoch, fmt.Sprintf("%p", v.text)})
		if args.ProjectionToken != "" && args.ProjectionToken != v.identity {
			return nil, fmt.Errorf("阅读内容已变化，请重新查询")
		}
		return v, nil
	case "definition":
		r := &a.commands.definitions
		d := r.drafts[args.Source]
		if !a.commands.library.open || r.editing != args.Source || a.commands.library.selected != args.Source || d == nil {
			return nil, fmt.Errorf("请先打开此定义的编辑器")
		}
		v.document = a.definitionText(d)
		v.reading = commandReadingValue(d.Reading)
	case "command-output":
		if !a.commands.panel.open || a.commands.panel.output == nil {
			return nil, fmt.Errorf("请先打开命令结果")
		}
		v.document = a.commands.panel.output
		v.reading = commandReadingValue(a.commands.panel.outputReading)
		v.args.Source = a.commands.panel.id
		if args.Source != "" && args.Source != v.args.Source {
			return nil, fmt.Errorf("命令结果已变化，请重新查询")
		}
	default:
		return nil, fmt.Errorf("未知阅读区域")
	}
	if v.document == nil || v.document.index == nil {
		return nil, fmt.Errorf("请先显示已加载的文本")
	}
	v.text = v.document.index
	scene := a.commandPanelScene()
	if args.Scope == "definition" {
		scene = a.commandLibraryScene()
	}
	v.identity = cmdkernel.Key([]any{a.commandRun(), scene, v.args.Scope, v.args.Source, args.Target, v.document.identity})
	v.lifetime = fmt.Sprintf("%s:%s:%s", a.commandRun(), args.Scope, v.document.lifetime)
	if args.ProjectionToken != "" && args.ProjectionToken != v.identity {
		return nil, fmt.Errorf("阅读内容已变化，请重新查询")
	}
	return v, nil
}

func preparedReaderRequest(args cmdexec.Args) readingcontrol.Request {
	return readingcontrol.Request{Mode: args.Mode, Direction: args.Direction, Line: args.Line, Folds: args.Folds, HasLine: args.Line != "" || args.Present["line"], HasProjection: args.ProjectionToken != "", AllowFolds: args.Scope == "definition" || args.Scope == "command-output" || args.Scope == "page" && args.Target == "source", Query: args.Query, CaseSensitive: args.CaseSensitive, WholeWord: args.WholeWord, Regexp: args.Regexp, InSelection: args.InSelection}
}

func (a *App) resolveReader(id string, args cmdexec.Args) (*readerIntent, error) {
	if a.closing {
		return nil, fmt.Errorf("应用正在关闭")
	}
	args = readerArgs(id, args)
	if args.Scope == "page" {
		if a.workspaceModalOpen() {
			return nil, fmt.Errorf("请先关闭当前面板")
		}
		if err := a.capturePageBodyReading(args); err != nil {
			return nil, err
		}
	}
	if args.Scope == "diagnostic" {
		if err := a.captureDiagnosticNativeReading(); err != nil {
			return nil, err
		}
	}
	if args.Scope == "definition" || args.Scope == "command-output" {
		if err := a.captureCommandNativeReading(args.Scope); err != nil {
			return nil, err
		}
	}
	m, err := a.readerMount(args)
	if err != nil {
		return nil, err
	}
	if m.file != nil {
		return a.resolveFileReader(m, args)
	}
	if m.text != nil {
		return a.resolveTextReader(m, args)
	}
	return nil, fmt.Errorf("阅读处理器缺少必要正文合同")
}

func (a *App) newReaderExecution(result cmdexec.Result, v *readerIntent) (*cmdexec.Execution, error) {
	if v == nil || v.file == nil && v.text == nil || readerFact.In(v.after) == nil {
		return nil, fmt.Errorf("阅读执行缺少必要正文合同")
	}
	k, err := cmdkernel.New(context.Background(), cmdkernel.Start{ExecutionID: result.RequestID, CommandID: result.CommandID, Guard: v.guard, Target: v.after})
	if err != nil {
		return nil, err
	}
	e := cmdexec.New(result, k, v)
	e.ApplicationControl = true
	k.OnTerminal = func() {
		v.file = nil
		v.text = nil
		v.args, v.mountArgs = cmdexec.Args{}, cmdexec.Args{}
		v.owner = nil
		v.page = nil
	}
	return e, nil
}

func (a *App) applyReader(e *cmdexec.Execution) error {
	v := readerOf(e)
	if v.file != nil {
		return a.applyFileReader(e)
	}
	if v.text != nil {
		return a.applyTextReader(e)
	}
	return fmt.Errorf("阅读执行缺少必要正文合同")
}

// Every mounted toolbar and editor shortcut uses this adapter. Its token is
// captured at mount time; a late callback cannot operate on replacement text.
type readerBinding struct {
	app  *App
	args cmdexec.Args
}

func (a *App) bindReader(args cmdexec.Args) readerBinding {
	if args.Target == "" {
		args.Target = "source"
	}
	m, err := a.readerMount(args)
	if err != nil {
		args.ProjectionToken = "unavailable"
		return readerBinding{app: a, args: args}
	}
	args = m.args
	args.ProjectionToken = m.identity
	return readerBinding{app: a, args: args}
}

func (a *App) pageReader(p *page, side string) readerBinding {
	for _, s := range a.sessions.All() {
		for _, candidate := range s.pages.All() {
			if candidate == p {
				return a.bindReader(cmdexec.Args{Scope: "page", Target: side, Repository: a.repositoryCommandKey(s), Page: p.id})
			}
		}
	}
	return readerBinding{app: a, args: cmdexec.Args{Scope: "page", Target: side, Page: p.id, ProjectionToken: "unmounted"}}
}

func (b readerBinding) send(mode, source string, edit func(*cmdexec.Args)) cmdexec.Result {
	args := b.args
	args.Mode = mode
	if edit != nil {
		edit(&args)
	}
	return b.app.invokeCommand("reader.control", source, args)
}

func (b readerBinding) fieldKey(kind string) string {
	key := cmdkernel.Key(struct{ Scope, Repository, Page, Source, Side, Kind string }{b.args.Scope, b.args.Repository, b.args.Page, b.args.Source, b.args.Target, kind})
	if b.args.Scope == "page" {
		region := "code"
		if b.args.Target == "old" || b.args.Target == "new" {
			region = "diff"
		}
		return "page/" + b.args.Page + "/reader/" + key + "/" + region
	}
	return "reader/" + key
}
