package app

// Native mount. Bind presentation values and menu choices to the live scene.

import (
	"fmt"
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
	text := english.Text([]string{c.Locale()})
	v := n.PanelView(navigator.PanelBinding{NoHover: a.prefs.NoListHover("navigator"), Scene: f.scene, Token: f.token, Lifetime: a.textLifetime("navigator")}, text,
		func(owner *session) (string, string) { return repoName(owner), owner.repo.Path })
	for i := range n.Count() {
		match := n.Match(i)
		candidate := match.Item
		row := match.View(n.Category(), n.Query(), a.navigatorCandidateIdentity(candidate), a.navigatorSubtitle(candidate, n.Context()), text, a.short, candidateReferences)
		if candidate.ReferenceMenu() {
			plan := a.newNavigationMenuPlan(candidate.Owner)
			if a.validateNav(candidate) == nil {
				row.Menu = a.navigationReferenceMenu(plan, sideRow{Kind: candidate.Kind, Target: candidate.Target, Label: candidate.Title})
				f.includeMenu(plan)
			}
		}
		v.Rows = append(v.Rows, row)
		f.candidates[candidate.ID] = candidate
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
		refs = candidate.Owner.referenceLookup().Token()
	}
	id, _ := navigatorActivation(candidate)
	policy := commandFormFor(id)
	return candidate.Identity(navigator.CandidateVersion{
		Run: a.commandRun(), Query: a.navigator.Query(), Category: a.navigator.Category(),
		Current: source(a.current()), Owner: source(candidate.Owner), Page: pageKey, References: refs, Commands: a.commandBook.Key(),
		Replay: policy.replay != sequence.NoReplay, CancelPage: policy.cancelPage,
	}, func() string {
		if owner := a.current(); owner != nil {
			return a.undoState(owner).Token
		}
		return ""
	}, func() string {
		if owner := a.current(); owner != nil && owner.current() != nil {
			p := owner.current()
			return fmt.Sprintf("%d:%d:%d:%d:%d", p.primaryJob.Seq, p.detailJob.Seq, p.fileJob.Seq, p.treeJob.Seq, p.searchJob.Seq)
		}
		return ""
	})
}
