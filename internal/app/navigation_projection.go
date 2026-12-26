package app

import (
	"fmt"
	"slices"
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/navigationview"

	"github.com/egoist/mygo/ui"
)

type navigationFrame struct {
	model               navigationview.Snapshot
	owner               *session
	page                *page
	epoch, pageInstance uint64
	run, scene, token   string
	candidates          map[string]navCandidate
	menus               map[string]*navigationMenuPlan
}

func (a *App) navigatorScene() string {
	focus := a.navigationFocus()
	return fmt.Sprintf("%s:navigator:%d:%d:%d", a.commandRun(), a.navigator.inputSession, focus.repository, focus.page)
}

func (f *navigationFrame) includeMenu(plan *navigationMenuPlan) {
	if f.menus == nil {
		f.menus = map[string]*navigationMenuPlan{}
	}
	for key := range plan.requests {
		f.menus[key] = plan
	}
}

func (a *App) navigatorProjection(c *ui.Context) navigationFrame {
	n := &a.navigator
	f := navigationFrame{owner: n.context, run: a.commandRun(), scene: a.navigatorScene(), token: a.navigatorToken(), candidates: make(map[string]navCandidate, len(n.results))}
	if f.owner != nil {
		f.epoch = f.owner.commandEpoch
		f.page = f.owner.current()
		if f.page != nil {
			f.pageInstance = f.page.commandInstance
		}
	}
	v := navigationview.Navigator{NoRowHover: a.prefs.NoListHover("navigator"), Scene: f.scene, Token: f.token, Open: a.palette, Query: n.query, QueryLifetime: a.textLifetime("navigator"), Category: navigatorCategoryID(n.category), Selected: n.row, Error: n.err, Reading: navigationview.Reading{Position: n.position, Version: n.readingVersion}}
	if n.focus {
		v.FocusSerial = n.focusSerial
	}
	v.RevealSerial, v.RevealIndex = n.revealSerial, n.revealIndex
	v.Categories = slices.Grow(v.Categories, len(navCategories))
	for i, category := range navCategories {
		v.Categories = append(v.Categories, navigationview.Choice{ID: navigatorCategories[i], Label: localize(c.Locale(), category)})
	}
	v.Context = localize(c.Locale(), "尚未打开仓库")
	if n.context != nil {
		v.Context = repoName(n.context)
		v.ContextTip = n.context.repo.Path
	}
	if n.category == "仓库" || n.category == "页面" {
		v.Context = localize(c.Locale(), "所有已打开仓库 / 最近仓库")
	}
	if v.ContextTip == "" {
		v.ContextTip = v.Context
	}
	v.Rows = slices.Grow(v.Rows, len(n.results))
	for _, match := range n.results {
		candidate := match.Item
		row := navigationview.Candidate{ID: candidate.ID, Key: a.navigatorCandidateIdentity(candidate), Title: candidate.Title, Subtitle: a.navigatorSubtitle(candidate, n.context), KindLabel: localize(c.Locale(), navKinds[candidate.Kind]), Icon: navIcon(candidate.Kind), Disabled: candidate.Disabled != "", Recent: candidate.Recent && n.category != "最近", ShowKind: navShowsKind(n.category, n.query), Highlight: slices.Clone(match.Highlight)}
		// Keep the full candidate searchable and accessible. Only the fixed footer is compact.
		row.Summary = strings.ReplaceAll(candidate.Detail, "\n", " · ")
		if candidate.Kind == "commit" && len(candidate.Target) >= 40 {
			row.Summary = strings.Replace(row.Summary, " · "+candidate.Target+" · ", " · "+a.short(candidate.Target)+" · ", 1)
		}
		if short := a.short(candidate.Target); candidate.Kind == "commit" && strings.HasPrefix(candidate.Title, short+" ") {
			row.Lead = len(short)
		}
		row.ActionHint = navAction(candidate, c.Locale())
		row.Description = candidate.Detail + "\n" + row.ActionHint
		if candidate.Star {
			row.Mark += "★ "
		}
		if candidate.Current {
			row.Mark += localize(c.Locale(), "当前 ")
		}
		row.Mark = strings.TrimSpace(row.Mark)
		if candidate.Kind == "branch" || candidate.Kind == "remote" || candidate.Kind == "tag" {
			plan := a.newNavigationMenuPlan(candidate.Owner)
			if a.validateNav(candidate) == nil {
				row.Menu = a.navigationReferenceMenu(plan, sideRow{Kind: candidate.Kind, Target: candidate.Target, Label: candidate.Title})
				f.includeMenu(plan)
			}
		}
		v.Rows = append(v.Rows, row)
		f.candidates[candidate.ID] = candidate
	}
	v.Count = fmt.Sprintf(localize(c.Locale(), "%d 项"), n.total)
	if n.total > 50 {
		v.Count = fmt.Sprintf(localize(c.Locale(), "前 50 / 共 %d 项"), n.total)
	}
	f.model = a.navigationModel(c, navigationview.Values{Navigator: v})
	return f
}

// Selection is intentionally excluded: hover may select a row before the
// same native gesture releases its activation. Target incarnations remain in.
func (a *App) navigatorCandidateIdentity(candidate navCandidate) string {
	source := func(owner *session) string {
		if owner == nil {
			return ""
		}
		pageKey := ""
		if p := owner.current(); p != nil {
			pageKey = fmt.Sprintf("%p:%d:%s:%d:%d:%d", p, p.commandInstance, p.currentPath, p.timeline.Selected().Revision(), p.detailJob.Seq, p.fileJob.Seq)
		}
		return fmt.Sprintf("%p:%d:%s:%s:%s", owner, owner.commandEpoch, owner.repo.Identity(), owner.repo.Path, pageKey)
	}
	pageKey := ""
	if candidate.Page != nil {
		pageKey = fmt.Sprintf("%p:%d", candidate.Page, candidate.Page.commandInstance)
	}
	refs := ""
	if candidate.Owner != nil {
		refs = candidate.Owner.referencesToken()
	}
	operation := ""
	if id, _ := navigatorActivation(candidate); id == "history.undo" || id == "history.redo" {
		if owner := a.current(); owner != nil {
			operation = a.undoState(owner).Token
		}
	} else if id == "page.cancel" {
		if owner := a.current(); owner != nil && owner.current() != nil {
			p := owner.current()
			operation = fmt.Sprintf("%d:%d:%d:%d:%d", p.primaryJob.Seq, p.detailJob.Seq, p.fileJob.Seq, p.treeJob.Seq, p.searchJob.Seq)
		}
	}
	return cmdkernel.Key([]any{operation, a.commandRun(), a.navigator.query, a.navigator.category, source(a.current()), source(candidate.Owner), pageKey, refs, candidate.ID, candidate.Kind, candidate.Target, candidate.Path, candidate.Command, candidate.Disabled, a.commands.definitions.key})
}
