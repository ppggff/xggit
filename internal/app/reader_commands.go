package app

// Cross-feature coordination. Resolve page and diagnostic text readers against their active
// document and visible side.

import (
	"fmt"

	"xggit/internal/cmdexec"
	"xggit/internal/feature/body"
	"xggit/internal/feature/palette"
	"xggit/internal/filereading"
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
	return p != nil && contentAccess(p).CanCapture(p.Kind())
}

func (a *App) readerSideVisible(p *page, side string) bool {
	return p.fileBody.ReaderVisible(p.Kind(), p.Preview(), side, func() int { return a.effectiveReadingOptions(p).Layout })
}

func (a *App) readerMount(args readerInput) (*readerMount, error) {
	target := body.ReaderTarget{Scope: args.Scope, Source: args.Source, Side: args.Target, Token: args.ProjectionToken}
	if err := target.CheckSide(); err != nil {
		return nil, err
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
		v.args.Repository, v.args.Page = a.repositoryCommandKey(s), p.ID()
		v.args.Source = body.ReaderSource(p.CurrentPath(), p.SourceRevision(), p.Comparison(), p.Mode(), p.Side())
		if err := target.CheckPage(v.args.Source, a.readerSideVisible(p, args.Target)); err != nil {
			return nil, err
		}
		v.identity = target.PageIdentity(a.commandRun(), v.args.Repository, v.args.Page, v.args.Source, a.fileBodyDocumentIdentity(p))
	case "diagnostic":
		shown, err := a.logs.Text(a.commandRun())
		if err != nil {
			return nil, err
		}
		v.text, v.reading, v.identity, v.args.Source = shown.Text, shown.Reading, shown.Identity, shown.Source
		if err := target.CheckSource(v.args.Source); err != nil {
			return nil, err
		}
	default:
		access, err := palette.ResolveReader(args.Scope, args.Source, a.commandPanel.State, a.commandLibrary, a.commandBook.Book, a.commandPanel.output != nil)
		if err != nil {
			return nil, err
		}
		v.args.Source, v.reading = access.Source, access.Reading
		if access.Draft != nil {
			v.document = a.definitionText(access.Draft)
		} else {
			v.document = a.commandPanel.output
			if err := target.CheckSource(v.args.Source); err != nil {
				return nil, err
			}
		}
		if v.document == nil || v.document.index == nil {
			return nil, fmt.Errorf("请先显示已加载的文本")
		}
		v.text = v.document.index
		var scene string
		if access.Draft != nil {
			scene = a.commandLibraryScene()
		} else {
			scene = a.commandPanelScene()
		}
		v.identity, v.lifetime = target.TextIdentity(a.commandRun(), scene, v.args.Source, v.document.identity, v.document.lifetime)
	}
	if err := target.CheckProjection(v.identity); err != nil {
		return nil, err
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
				return a.bindReader(readerInput{Scope: "page", Target: side, Repository: a.repositoryCommandKey(s), Page: p.ID()})
			}
		}
	}
	return readerBinding{app: a, args: readerInput{Scope: "page", Target: side, Page: p.ID(), ProjectionToken: "unmounted"}}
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
	return cmdexec.ReaderFieldKey(b.args.Scope, b.args.Repository, b.args.Page, b.args.Source, b.args.Target, kind)
}

type readerInput = body.ReaderInput
