package navigator

import (
	"fmt"
	"slices"
	"strings"
	"xggit/internal/gitread"
	"xggit/internal/navigationview"
)

type PanelBinding struct {
	NoHover                bool
	Scene, Token, Lifetime string
}

func (n Model[O, P]) PanelView(binding PanelBinding, text func(string) string, owner func(O) (string, string)) navigationview.Navigator {
	var absent O
	v := navigationview.Navigator{NoRowHover: binding.NoHover, Scene: binding.Scene, Token: binding.Token, Open: n.Open(), Query: n.Query(), QueryLifetime: binding.Lifetime, Category: CategoryID(n.Category()), Selected: n.Row(), Error: n.Err(), Reading: navigationview.Reading{Position: n.Position(), Version: n.ReadingVersion()}}
	if n.Focus() {
		v.FocusSerial = n.FocusSerial()
	}
	v.RevealSerial, v.RevealIndex = n.RevealSerial(), n.RevealIndex()
	categories, ids := Categories(), CategoryIDs()
	v.Categories = slices.Grow(v.Categories, len(categories))
	for i, category := range categories {
		v.Categories = append(v.Categories, navigationview.Choice{ID: ids[i], Label: text(category)})
	}
	v.Context = text("尚未打开仓库")
	if n.Context() != absent {
		v.Context, v.ContextTip = owner(n.Context())
	}
	if n.Category() == "仓库" || n.Category() == "页面" {
		v.Context = text("所有已打开仓库 / 最近仓库")
	}
	if v.ContextTip == "" {
		v.ContextTip = v.Context
	}
	v.Rows = slices.Grow(v.Rows, n.Count())
	v.Count = fmt.Sprintf(text("%d 项"), n.Total())
	if n.Total() > 50 {
		v.Count = fmt.Sprintf(text("前 50 / 共 %d 项"), n.Total())
	}

	return v
}
func (match Match[O, P]) View(category, query, identity, subtitle string, text, short func(string) string, refs func(O) []gitread.Ref) navigationview.Candidate {
	candidate := match.Item
	row := navigationview.Candidate{ID: candidate.ID, Key: identity, Title: candidate.Title, Subtitle: subtitle, KindLabel: text(KindLabel(candidate.Kind)), Icon: Icon(candidate.Kind), Disabled: candidate.Disabled != "", Recent: candidate.Recent && category != "最近", ShowKind: ShowsKind(category, query), Highlight: match.Highlight}
	// Keep the full candidate searchable and accessible. Only the fixed footer is compact.
	row.Summary = strings.ReplaceAll(candidate.Detail, "\n", " · ")
	if candidate.Kind == "commit" && len(candidate.Target) >= 40 {
		row.Summary = strings.Replace(row.Summary, " · "+candidate.Target+" · ", " · "+short(candidate.Target)+" · ", 1)
	}
	if prefix := short(candidate.Target); candidate.Kind == "commit" && strings.HasPrefix(candidate.Title, prefix+" ") {
		row.Lead = len(prefix)
	}
	row.ActionHint = candidate.ActionHint(text, refs)
	row.Description = candidate.Detail + "\n" + row.ActionHint
	if candidate.Star {
		row.Mark += "★ "
	}
	if candidate.Current {
		row.Mark += text("当前 ")
	}
	row.Mark = strings.TrimSpace(row.Mark)
	return row
}

func (candidate Candidate[O, P]) ReferenceMenu() bool {
	return candidate.Kind == "branch" || candidate.Kind == "remote" || candidate.Kind == "tag"
}
