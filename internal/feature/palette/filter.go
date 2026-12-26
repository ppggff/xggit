package palette

import (
	"fmt"
	"reflect"
	"slices"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

func (w Window) prepareLibrary(h Host, op action, args LibraryArgs) (*Change, error) {
	p := &w.Library
	if op != opLibraryOpen && !p.open {
		return nil, fmt.Errorf("请先打开命令库")
	}
	if args.ProjectionToken != "" && args.ProjectionToken != w.LibraryToken() {
		return nil, fmt.Errorf("命令库状态已变化，请重新查询")
	}
	before := p.Save()
	after := before
	effect := "command.library.filtered"
	if op == opLibraryOpen || op == opLibraryFilter {
		if err := prepareCommandLibraryFilter(&after, args); err != nil {
			return nil, err
		}
		if before.Query != after.Query || before.Kind != after.Kind || before.Source != after.Source {
			after.ListY = 0
		}
	}
	switch op {
	case opLibraryOpen:
		after.Open = true
		if args.Target != "" {
			if !w.Knows(args.Target) {
				return nil, fmt.Errorf("未知命令")
			}
			after.Selected = args.Target
			if before.Selected != after.Selected {
				after.DetailsY = 0
			}
		}
		effect = "panel.opened"
	case opLibraryFilter:
		if args.Query == nil && args.Kind == "" && args.Source == "" {
			return nil, fmt.Errorf("请提供命令搜索或类型")
		}
	case opLibrarySelect:
		if !slices.Contains(h.Matching(), args.Target) {
			return nil, fmt.Errorf("命令不在当前列表中")
		}
		after.Selected = args.Target
		if before.Selected != after.Selected {
			after.DetailsY = 0
		}
		effect = "command.library.selected"
	}
	token := w.LibraryToken()
	beforeFact, afterFact := libraryAux(before), libraryAux(after)
	beforeFact.Session, afterFact.Session = p.panelSession, p.panelSession
	if !before.Open && after.Open {
		afterFact.Session++
	}
	return &Change{kind: effect, before: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(beforeFact)}}, after: cmdkernel.Target{Facts: cmdkernel.Facts{feature.PanelFact.Of(afterFact)}}, changed: !reflect.DeepEqual(before, after), libraryToken: token, edit: func(r *Book, p *Library, _ string) {
		if before.Query != after.Query || before.Kind != after.Kind || before.Source != after.Source {
			p.listVersion++
		}
		if before.Selected != after.Selected {
			p.detailsVersion++
		}
		if (op == opLibraryOpen && args.Target != "") || op == opLibrarySelect {
			p.revealSerial++
		}
		p.panelSession = afterFact.Session
		p.open, p.query, p.kind, p.selected, p.source = after.Open, after.Query, after.Kind, after.Selected, after.Source
		p.list.Y, p.details.Y = after.ListY, after.DetailsY
		p.revision++
		if op == opLibrarySelect || op == opLibraryOpen {
			if r.drafts[p.selected] != nil {
				r.editing = p.selected
			}
		}
	}}, nil
}

func prepareCommandLibraryFilter(after *SavedLibrary, args LibraryArgs) error {
	if args.Query != nil {
		if len(*args.Query) > LibraryQueryLimit {
			return fmt.Errorf("命令搜索超过上限")
		}
		after.Query = *args.Query
	}
	if args.Kind != "" {
		if !slices.Contains([]string{"all", "action", "query", "preset", "composite"}, args.Kind) {
			return fmt.Errorf("命令类型无效")
		}
		after.Kind = args.Kind
	}
	if args.Source != "" {
		if !slices.Contains([]string{"all", "builtin", "user", "archived"}, args.Source) {
			return fmt.Errorf("命令来源无效")
		}
		after.Source = args.Source
	}
	return nil
}
