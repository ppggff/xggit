package app

// Native mount. Bind the selected commit and message to a details frame and validate its
// reports.

import (
	"encoding/json"
	"fmt"
	"time"
	"xggit/internal/feature"
	"xggit/internal/feature/cli"
	"xggit/internal/feature/detail"
	"xggit/internal/feature/discussion"
	"xggit/internal/workspacesnapshot"

	"github.com/egoist/mygo/ui"

	"xggit/internal/bookmark"
	"xggit/internal/cmdexec"
	"xggit/internal/cmdkernel"
	"xggit/internal/collaboration"
	"xggit/internal/collaborationview"
	"xggit/internal/detailui"
	"xggit/internal/detailview"
	"xggit/internal/feature/compare"
	"xggit/internal/gitread"
	"xggit/internal/pagekind"
	"xggit/internal/preferences"
	"xggit/internal/typeface"
)

type detailFrame struct {
	comments      collaborationview.Model
	owner         *session
	page, display *page
	guard         cmdkernel.Guard
	scene, token  string
	model         detailview.Snapshot
	workspace     detailview.Workspace
	requests      map[string]UICommandRequest
}

func (a *App) detailScene(s *session, p *page) string {
	return a.pageMountScene("detail", s, p)
}

func detailsPanelAvailable(p *page) bool {
	return p != nil && detail.PanelAvailable(p, p.restoreUnfinished(), p.behavior().details)
}
func (a *App) detailFrameToken(s *session, p *page) string {
	d := renderedDetailPage(p)
	return cmdkernel.Key([]any{a.detailScene(s, p), p.timeline.Selected().Revision(), p.CommitID(), p.Comparison(), p.compare.Only(), p.comparison().Observe(), p.Scope(), p.info.Parent(), p.info.Part(), p.detail.Next().ModeFor(p.Mode()), p.CurrentPath(), p.info.Info(), p.compare.Metadata(), p.notes.Open(), p.files.Hidden(), p.info.Hidden(), p.info.Focused(), p.infoReadingVersion, p.restoreParked(), p.restoring(), p.listTarget() != nil, p.detail.Next().Selected, p.detailJob.Seq, p.detailJob.Busy, p.fileJob.Seq, p.fileJob.Busy, p.primaryJob.Seq, p.primaryJob.Busy, d.comparison().InfoDocument(), d.loadingSnapshot, a.prefs.History, a.prefs.Files, a.layoutSize("commit-info", p), a.prefs.HashLength, bookmark.Index(a.prefs.Stars[s.repo.Identity()], bookmark.Bookmark{Kind: "commit", Target: d.CommitID()})})
}

func (a *App) projectDetail(c *ui.Context, s *session, p *page, includeCommitInfo bool) detailFrame {
	d := renderedDetailPage(p)
	f := detailFrame{owner: s, page: p, display: d, guard: a.historyOwnerGuard(s, p), scene: a.detailScene(s, p), token: a.detailFrameToken(s, p), requests: map[string]UICommandRequest{}}
	paint := a.paint(c)
	font, size := typeface.Of(a.prefs.Typefaces, "detail", a.prefs.Font, a.prefs.FontSize)
	background, foreground := a.colors.Match(c.Theme().Dark)
	text := detail.CommitText{Source: func() (gitread.Query, workspacesnapshot.AppListFind) {
		return p.timeline.Query(), p.activeHistoryFind()
	}, Text: english.Text([]string{c.Locale()}), Font: font, Size: size, Background: background, Foreground: foreground, Muted: c.Theme().TextMuted}
	control := func(label, icon, id string, args detailControlInput, disabled bool) detailview.Control {
		definition, _ := findCommand(id)
		repository, page := feature.AddressFields(definition.Parameters)
		if repository && args.Repository == "" {
			args.Repository = a.repositoryCommandKey(s)
		}
		if page && args.Page == "" {
			args.Page = p.ID()
		}
		data, argumentKey := cmdexec.EncodeControlArgs(args)
		key := id + ":" + argumentKey
		if !disabled {
			f.requests[key] = UICommandRequest{Version: UICommandSchema, ID: id, Arguments: data, Source: "button"}
		}
		color := paint.Control(icon)
		caption := text.Text(label)
		return detailview.Control{Key: key, Label: caption, Tooltip: caption, Icon: icon, IconColor: color, Disabled: disabled}
	}
	w := detailview.Workspace{Scene: f.scene, Token: f.token, History: a.prefs.History}
	if p.Kind() == pagekind.Todo {
		w.MarkLayers = cli.TodoMarkLayers(a.activeCLIMarks(s, p))
	}
	live := detail.LiveDetail{
		State: p.info, Kind: p.Kind(), OID: p.CommitID(), Subject: p.CommitSubject(), QueryKind: p.timeline.Criteria().Kind, Notice: p.Notice(),
		Pending: detailTargetPending(p), Unfinished: p.restoreUnfinished(), Restoring: p.restoring(), Busy: p.detailJob.Busy, Started: p.detailJob.Started, Notes: p.notes.Open(),
		Comparison: p.Comparison(), Compact: p.compare.Compact(), Listed: p.compare.Listed(), HasTable: p.hasComparisonTable(), Visiting: p.compare.Visiting(), Explicit: p.comparison().Explicit(), Metadata: p.compare.Metadata(),
		SwapBlocked: func() bool { return p.comparisonReading().SwapBlocked() != "" },
	}
	if live.Restoring {
		live.RestorePath, live.RestoreError = p.restoreLocation(), jobErrorFor(c, p.primaryReadSlot())
	}
	shown := detail.DisplayedDetail{
		State: d.info, Kind: d.Kind(), Loading: d.loadingSnapshot, Previous: d != p, OnlyFile: d.OnlyFile(), Selected: d.timeline.Selected().Len(), Files: d.files.Len(), FilesHidden: d.files.Hidden(), Filter: d.files.Options().Filter(),
		Commit: d.Commit(), Comparison: d.Comparison(), Scope: d.Scope(), Visiting: d.compare.Visiting(), Explicit: d.comparison().Explicit(),
		Pair: func() [2]gitread.Commit { return d.comparison().Commits() }, SwapBlocked: func() bool { return d.comparisonReading().SwapBlocked() != "" },
		Mode: d.Mode(), RequestedMode: d.detail.Next().ModeFor(d.Mode()), DetailError: d.detailJob.Err, FileError: d.fileJob.Err, DetailBusy: d.detailJob.Busy, FileBusy: d.fileJob.Busy,
	}
	if d.Kind() == pagekind.Working {
		shown.Counts = d.visibleWorkingCounts()
	}
	v := detailview.Values{Scene: f.scene, Token: f.token, DocumentID: d.comparison().InfoDocument(), ReadingVersion: d.infoReadingVersion, Reading: d.infoReadingValue(),
		FilesHidden: p.files.Hidden(), Files: a.prefs.Files, CommitInfoHeight: a.layoutSize("commit-info", p), Background: a.colors.Region(c.Theme(), "detail"), MenuBorder: paint.Widget("action.border"), MenuDecorated: paint.Decorated("action.border"),
		Comparison: comparisonLabel(a, d), ComparisonTooltip: compare.Identity(d.Comparison()), Avatars: a.avatarProjection(c, p), Error: jobErrorFor(c, &p.detailJob)}
	v.Font, v.FontSize = typeface.Of(a.prefs.Typefaces, "detail", "", 0)
	frame := detail.Frame{
		Live: live, Shown: shown, Text: text.Text, Short: a.short, TextFormat: text, Format: english.History(c.Locale()),
		ScopeLabel: discussion.ScopeLabel, Parts: compare.Parts, MetadataPanel: compare.Metadata,
		Icons: appIcons, DiscussionIcon: paint.Icon("discussion"), Worktree: s.repo.Path,
		HashLength: preferences.HashLength(a.prefs.HashLength), Starred: bookmark.Index(a.prefs.Stars[s.repo.Identity()], bookmark.Bookmark{Kind: "commit", Target: d.CommitID()}) >= 0,
	}
	mount := detail.Mount{
		Control: control, After: func(delay time.Duration) { c.After(delay) }, MainPage: func() string { return s.pages.At(0).ID() },
		RegisterComments: func() {
			raw, _ := json.Marshal(collaboration.Request{Repository: a.repositoryCommandKey(s), Page: p.ID(), Kind: "toggle"})
			f.requests["collaboration-toggle"] = UICommandRequest{Version: UICommandSchema, ID: "collaboration.view", Arguments: raw, Source: "button"}
		},
		Comments: func() (bool, bool) {
			f.comments = a.collaborationModel(s, p, true, nil, c.Locale())
			return f.comments.HeaderOnly(), f.comments.FitsContent()
		},
	}
	f.workspace, f.model = frame.Project(mount, w, v, includeCommitInfo)
	return f
}

func (a *App) detailFrameValid(f detailFrame) bool {
	return !a.closing && a.current() == f.owner && f.owner.current() == f.page && f.display == renderedDetailPage(f.page) && f.guard.Matches(a.liveOpenPageGuard(f.owner, f.page)) && f.token == a.detailFrameToken(f.owner, f.page)
}
func (a *App) consumeDetailReport(f detailFrame, report detailui.Report) error {
	shown := f.model.ReportTarget()
	if !a.detailFrameValid(f) || !detail.AcceptReport(report, f.scene, f.token, shown) {
		return fmt.Errorf("详情场景已变化")
	}
	f.display.captureInfoComponentPose()
	for _, action := range report.Actions {
		if !a.detailFrameValid(f) || !detail.AcceptAction(action, report.Scene, f.token) {
			return fmt.Errorf("原详情意图已失效")
		}
		var request UICommandRequest
		if action.Key == "resize" {
			args, pageScoped, err := detail.ResizeControl(action, f.display == f.page, shown)
			if err != nil {
				return err
			}
			if pageScoped {
				args.Repository, args.Page = a.repositoryCommandKey(f.owner), f.page.ID()
			}
			request = UICommandRequest{Version: UICommandSchema, ID: "layout.resize", Arguments: cmdexec.EncodeArgs(args), Source: "button"}
		} else {
			var ok bool
			request, ok = f.requests[action.Key]
			if !ok {
				return fmt.Errorf("详情控件缺少正式命令")
			}
			request.Source = action.Source
		}
		result := a.ExecuteUICommand(request)
		if result.Error != nil {
			return fmt.Errorf("%s", result.Error.Message)
		}
	}
	return nil
}

type detailControlInput = detail.ControlInput

func (a *App) beginDetailMount() { a.detailMount.rendered = false }

func (a *App) releaseHiddenDetail() {
	if a.detailUI != nil {
		a.detailMount.releaseHidden((*page).captureInfoComponentPose, a.detailUI.Release)
	}
}
