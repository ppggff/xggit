package app

// Native mount. Bind presentation values and menu choices to the live scene.

import (
	"fmt"
	"slices"
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature/navigator"
	"xggit/internal/feature/sequence"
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
	return fmt.Sprintf("%s:navigator:%d:%d:%d", a.commandRun(), a.navigator.InputSession(), focus.repository, focus.page)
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
	n := a.navigator
	f := navigationFrame{owner: n.Context(), run: a.commandRun(), scene: a.navigatorScene(), token: a.navigatorToken(), candidates: make(map[string]navCandidate, n.Count())}
	if f.owner != nil {
		f.epoch = f.owner.commandEpoch
		f.page = f.owner.current()
		if f.page != nil {
			f.pageInstance = f.page.commandInstance
		}
	}
	v := navigationview.Navigator{NoRowHover: a.prefs.NoListHover("navigator"), Scene: f.scene, Token: f.token, Open: a.navigator.Open(), Query: n.Query(), QueryLifetime: a.textLifetime("navigator"), Category: navigator.CategoryID(n.Category()), Selected: n.Row(), Error: n.Err(), Reading: navigationview.Reading{Position: n.Position(), Version: n.ReadingVersion()}}
	if n.Focus() {
		v.FocusSerial = n.FocusSerial()
	}
	v.RevealSerial, v.RevealIndex = n.RevealSerial(), n.RevealIndex()
	categories, ids := navigator.Categories(), navigator.CategoryIDs()
	v.Categories = slices.Grow(v.Categories, len(categories))
	for i, category := range categories {
		v.Categories = append(v.Categories, navigationview.Choice{ID: ids[i], Label: localize(c.Locale(), category)})
	}
	v.Context = localize(c.Locale(), "尚未打开仓库")
	if n.Context() != nil {
		v.Context = repoName(n.Context())
		v.ContextTip = n.Context().repo.Path
	}
	if n.Category() == "仓库" || n.Category() == "页面" {
		v.Context = localize(c.Locale(), "所有已打开仓库 / 最近仓库")
	}
	if v.ContextTip == "" {
		v.ContextTip = v.Context
	}
	v.Rows = slices.Grow(v.Rows, n.Count())
	for i := range n.Count() {
		match := n.Match(i)
		candidate := match.Item
		row := navigationview.Candidate{ID: candidate.ID, Key: a.navigatorCandidateIdentity(candidate), Title: candidate.Title, Subtitle: a.navigatorSubtitle(candidate, n.Context()), KindLabel: localize(c.Locale(), navigator.KindLabel(candidate.Kind)), Icon: navigator.Icon(candidate.Kind), Disabled: candidate.Disabled != "", Recent: candidate.Recent && n.Category() != "最近", ShowKind: navigator.ShowsKind(n.Category(), n.Query()), Highlight: match.Highlight}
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
	v.Count = fmt.Sprintf(localize(c.Locale(), "%d 项"), n.Total())
	if n.Total() > 50 {
		v.Count = fmt.Sprintf(localize(c.Locale(), "前 50 / 共 %d 项"), n.Total())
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
			pageKey = fmt.Sprintf("%p:%d:%s:%d:%d:%d", p, p.commandInstance, p.CurrentPath(), p.timeline.Selected().Revision(), p.detailJob.Seq, p.fileJob.Seq)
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
	id, _ := navigatorActivation(candidate)
	policy := commandFormFor(id)
	if policy.replay != sequence.NoReplay {
		if owner := a.current(); owner != nil {
			operation = a.undoState(owner).Token
		}
	} else if policy.cancelPage {
		if owner := a.current(); owner != nil && owner.current() != nil {
			p := owner.current()
			operation = fmt.Sprintf("%d:%d:%d:%d:%d", p.primaryJob.Seq, p.detailJob.Seq, p.fileJob.Seq, p.treeJob.Seq, p.searchJob.Seq)
		}
	}
	return cmdkernel.Key([]any{operation, a.commandRun(), a.navigator.Query(), a.navigator.Category(), source(a.current()), source(candidate.Owner), pageKey, refs, candidate.ID, candidate.Kind, candidate.Target, candidate.Path, candidate.Command, candidate.Disabled, a.commandBook.Key()})
}
