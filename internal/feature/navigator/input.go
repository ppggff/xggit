package navigator

import (
	"fmt"
	"slices"
	"xggit/internal/feature"
)

// Input describes a single gesture. Opening and selection use their own
// argument declarations and cannot submit undeclared input fields.
type Input struct {
	Query           *string `json:"query,omitempty"`
	Category        string  `json:"category,omitempty"`
	ProjectionToken string  `json:"projectionToken,omitempty"`
}
type Selection struct {
	Target          string `json:"target,omitempty"`
	Direction       string `json:"direction,omitempty"`
	ProjectionToken string `json:"projectionToken,omitempty"`
}

type Request struct {
	Input
	Target, Direction string
	Open, Select      bool
}
type Change[O, P comparable] struct {
	Kind          string
	Applies       bool
	Before, After feature.PanelSummary
	Next          Model[O, P]
}

func (n Model[O, P]) Prepare(args Request, token func() string, context Context[O], text func(string) string, load func(bool) Source[O, P]) (Change[O, P], error) {
	if !args.Open && !n.open {
		return Change[O, P]{}, fmt.Errorf("请先打开快速跳转")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != token() {
		return Change[O, P]{}, fmt.Errorf("跳转候选已变化，请重新查询")
	}
	v := Change[O, P]{Before: n.Summary(), Next: n}
	if args.Open {
		if n.open {
			v.Next.focus = true
			v.Next.focusSerial++
			v.After, v.Kind, v.Applies = v.Next.Summary(), "navigator.focus.requested", !n.focus
			return v, nil
		}
		next := Model[O, P]{panelState: State{open: true, category: "全部"}, row: -1, focus: true, context: context.Owner, revision: n.revision + 1, inputSession: n.inputSession + 1, focusSerial: n.focusSerial + 1, readingVersion: n.readingVersion + 1, dirty: true}
		v.Next = next.Capture(load).Refresh(context, text)
		v.After, v.Kind, v.Applies = v.Next.Summary(), "panel.opened", true
		return v, nil
	}
	if args.Select {
		row := -1
		if args.Target != "" {
			if args.Direction != "" {
				return Change[O, P]{}, fmt.Errorf("请选择目标或方向")
			}
			for i, m := range n.results {
				if m.Item.ID == args.Target {
					row = i
					break
				}
			}
		} else if args.Direction == "next" || args.Direction == "previous" {
			delta := 1
			if args.Direction == "previous" {
				delta = -1
			}
			if len(n.results) > 0 {
				row = n.row
				for i := 0; i < len(n.results); i++ {
					row = (row + delta + len(n.results)) % len(n.results)
					if n.results[row].Item.Disabled == "" {
						break
					}
				}
			}
		} else {
			return Change[O, P]{}, fmt.Errorf("请选择目标或方向")
		}
		if row < 0 || row >= len(n.results) || n.results[row].Item.Disabled != "" {
			return Change[O, P]{}, fmt.Errorf("跳转候选不可用")
		}

		v.Next.row = row
		v.Next.selectedID = n.results[row].Item.ID
		v.Next.revision++
		if args.Direction != "" {
			v.Next.revealSerial++
			v.Next.revealIndex = row
		}
		v.After, v.Kind, v.Applies = v.Next.Summary(), "navigator.selection.applied", n.selectedID != v.Next.selectedID
		return v, nil
	}
	if args.Query == nil && args.Category == "" {
		return Change[O, P]{}, fmt.Errorf("请提供跳转输入或类型")
	}
	query, category := n.query, n.category
	if args.Query != nil {
		query = *args.Query
	}
	if args.Category != "" {
		i := slices.Index(navigatorCategories, args.Category)
		if i < 0 {
			return Change[O, P]{}, fmt.Errorf("跳转类型无效")
		}
		category = navCategories[i]
	}

	x := Model[O, P]{panelState: State{open: true, query: query, category: category, selectedID: n.selectedID}, lastQuery: n.lastQuery, lastCategory: n.lastCategory, source: n.source, commits: n.commits, sourceIncludesCommits: n.sourceIncludesCommits, context: n.context, row: n.row, revision: n.revision + 1, dirty: n.dirty}
	x = x.Capture(load).Refresh(context, text)
	v.After = x.Summary()
	v.Applies = query != n.query || category != n.category || n.dirty
	v.Kind = "navigator.input.applied"
	x.focus, x.focusSerial, x.inputSession = n.focus, n.focusSerial, n.inputSession
	x.readingVersion = n.readingVersion + 1
	x.revealSerial, x.revealIndex = n.revealSerial+1, x.row
	v.Next = x
	return v, nil
}
