package app

// Cross-feature coordination. Resolve page and diagnostic text readers against their active
// document and visible side.

import (
	"fmt"
	"xggit/internal/feature/palette"

	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/filereading"
	"xggit/internal/pagekind"
	"xggit/internal/readingcontrol"
	"xggit/internal/stdreader"
)

type readerMount struct {
	file     *filereading.Model
	text     *readingcontrol.Text
	document *commandText
	reading  stdreader.ReadingState
	lifetime string
	args     readerInput
	owner    *session
	page     *page
	identity string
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

func (a *App) readerMount(args readerInput) (*readerMount, error) {
	if args.Scope != "page" && args.Target != "" && args.Target != "source" {
		return nil, fmt.Errorf("此阅读区域只支持 source 文本侧")
	}
	v := &readerMount{args: args}
	switch args.Scope {
	case "page":
		s, p, err := a.commandOwnerPage(cmdexec.Address{Repository: args.Repository, Page: args.Page}, acceptsPageReader)
		if err != nil {
			return nil, err
		}
		v.owner, v.page = s, p
		v.file = p.fileBody.Model()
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
		shown, err := a.logs.Text(a.commandRun())
		if err != nil {
			return nil, err
		}
		v.text, v.reading, v.identity, v.args.Source = shown.Text, shown.Reading, shown.Identity, shown.Source
		if args.Source != "" && args.Source != v.args.Source {
			return nil, fmt.Errorf("日志正文已变化，请重新查询")
		}
		if args.ProjectionToken != "" && args.ProjectionToken != v.identity {
			return nil, fmt.Errorf("阅读内容已变化，请重新查询")
		}
		return v, nil
	case "definition":
		r := a.commandBook
		d := r.Draft(args.Source)
		if !a.commandLibrary.Open() || r.Editing() != args.Source || a.commandLibrary.Selected() != args.Source || d == nil {
			return nil, fmt.Errorf("请先打开此定义的编辑器")
		}
		v.document = a.definitionText(d)
		v.reading = palette.ReadingValue(d.Reading)
	case "command-output":
		if !a.commandPanel.Open() || a.commandPanel.output == nil {
			return nil, fmt.Errorf("请先打开命令结果")
		}
		v.document = a.commandPanel.output
		v.reading = palette.ReadingValue(a.commandPanel.Reading())
		v.args.Source = a.commandPanel.ID()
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

// Every mounted toolbar and editor shortcut uses this adapter. Its token is
// captured at mount time; a late callback cannot operate on replacement text.
type readerBinding struct {
	app  *App
	args readerInput
}

func (a *App) bindReader(args readerInput) readerBinding {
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
				return a.bindReader(readerInput{Scope: "page", Target: side, Repository: a.repositoryCommandKey(s), Page: p.id})
			}
		}
	}
	return readerBinding{app: a, args: readerInput{Scope: "page", Target: side, Page: p.id, ProjectionToken: "unmounted"}}
}

func (b readerBinding) send(mode, source string, edit func(*readerInput)) cmdexec.Result {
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

// readerInput captures the reader's mount and its bounded edit. Its wire
// fields remain in public order, including an explicit empty line last.
type readerInput struct {
	cmdexec.Empty
	LineSet         bool    `json:"-"`
	Folds           string  `json:"folds,omitempty"`
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Source          string  `json:"source,omitempty"`
	Scope           string  `json:"scope,omitempty"`
	CaseSensitive   *bool   `json:"caseSensitive,omitempty"`
	WholeWord       *bool   `json:"wholeWord,omitempty"`
	InSelection     *bool   `json:"inSelection,omitempty"`
	Line            string  `json:"line,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	Direction       string  `json:"direction,omitempty"`
	Repository      string  `json:"repository,omitempty"`
	Page            string  `json:"page,omitempty"`
	Target          string  `json:"target,omitempty"`
	Query           *string `json:"query,omitempty"`
	Regexp          *bool   `json:"regexp,omitempty"`
}

func (v readerInput) SendEmptyLine() bool { return v.LineSet && v.Line == "" }
