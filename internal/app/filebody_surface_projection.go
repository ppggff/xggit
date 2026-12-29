package app

// Native mount. Project controls, module actions and document choices for the mounted file
// body.

import (
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/body"
	"xggit/internal/feature/detail"
	"xggit/internal/feature/discussion"
	"xggit/internal/feature/pages"
	"xggit/internal/filebodyview"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"

	"github.com/egoist/mygo/ui"
)

type bodyMenuInput = body.MenuInput

func (f *fileBodyFrame) registerBodyItem(id string, args body.MenuInput, key string, disabled bool) string {
	definition, _ := findCommand(id)
	args = args.Addressed(id, definition.Parameters, f.owner.repo.Identity(), f.page.ID())
	payload := cmdexec.EncodeArgs(args)
	if key == "" {
		key = id + ":" + cmdkernel.Key(payload)
	}
	if !disabled {
		f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: id, Arguments: payload, Source: "menu"}
	}
	return key
}

func (a *App) projectFileBodySurface(c *ui.Context, s *session, p *page) (fileBodyFrame, error) {
	f, err := a.projectFileBodyText(c, s, p)
	if err != nil {
		return f, err
	}
	f.requests = map[string]UICommandRequest{}
	menu := body.MenuBuilder{Text: english.Text([]string{c.Locale()}), Short: a.short, Register: f.registerBodyItem}
	failure := ""
	if p.fileJob.Err != "" {
		failure = jobErrorFor(c, &p.fileJob)
	}
	var v filebodyview.Surface
	if p.Kind() == pagekind.Artifact {
		v = p.fileBody.ArtifactSurface(menu, body.ArtifactInput{Comparison: p.Comparison(), Commit: p.Commit(),
			Loading: p.loadingSnapshot, Busy: p.fileJob.Busy, ExportBusy: a.exports.Slot().Busy,
			Failure: p.fileJob.Err, ErrorLabel: failure, Notice: p.info.Notice()})
	} else {
		in := a.bodySurfaceInput(p, menu, failure)
		v = p.fileBody.Surface(menu, &in)
	}
	paint := a.paint(c)
	for name, image := range appIcons {
		v.Icons = append(v.Icons, filebodyview.Icon{Name: name, Image: image, Color: paint.Icon(name)})
	}
	f.model = f.model.WithSurface(v)
	return f, nil
}

// Read all menu arguments from the same live frame, including a single
// diff reading for every expansion and context option offered together.
func (a *App) bodySurfaceInput(p *page, menu body.MenuBuilder, failure string) body.SurfaceInput {
	opts := a.effectiveReadingOptions(p)
	file := p.File()
	in := body.SurfaceInput{
		Kind: p.Kind(), Path: p.CurrentPath(), Hint: p.files.Hint(p.CurrentPath()), Scope: p.Scope(), File: file, Comparison: p.Comparison(),
		Preview: p.Preview(), Side: p.Side(), Files: p.files.Len(), PanelHidden: p.files.Hidden(), Markdown: p.md != nil,
		Loading: p.loadingSnapshot, Busy: p.fileJob.Busy, Failure: p.fileJob.Err, ErrorLabel: failure,
		DetailBusy: p.detailJob.Busy, DetailError: p.detailJob.Err, Notice: p.info.Notice(), Displayed: hasDisplayedFile(p),
		Layout: opts.Layout, Wrap: opts.Wrap, SourceWrap: opts.SourceWrap, ShowWhitespace: opts.ShowWhitespace,
		NavigationSide: p.FileNavigationSide(p.hasDiff()), Sides: detail.AvailableSides(p.ReadingTarget()),
		Remote: p.repo.Endpoint.Host != "", HashLength: preferences.HashLength(a.prefs.HashLength), ParentID: detail.ParentID,
		ScopeLabel: discussion.ScopeLabel(p.Scope()), Counts: p.visibleWorkingCounts,
		Locate: func(side int) body.FileActions {
			location := p.LocationFor(p.repo, file, side)
			hr, hp := location.Target(true)
			br, bp := location.Target(false)
			return body.FileActions{HistoryRevision: hr, HistoryPath: hp, BlameRevision: br, BlamePath: bp,
				HistoryAvailable: pages.ValidFile(p.repo.EmptyTree, hr, hp), BlameAvailable: pages.ValidFile(p.repo.EmptyTree, br, bp)}
		},
	}
	in.Observe(p.fileBody, body.SurfaceSources{
		Filter: p.files.Options().Filter(), Context: opts.Context, Roots: func() int { return p.files.Tree().RootCount() },
		Pose: func() filebodyview.Reading { return p.fileBodyReadingValue() }, Compared: func() bool { return p.comparison().Explicit() }, Page: func() body.Page { return a.bodyDescription(p) },
	})
	for _, v := range copyPathValues(p, p.CurrentPath()) {
		in.PathMenu = append(in.PathMenu, menu.CopyPath(v.Label, v.Kind, v.Target, v.Text))
	}
	return in
}
