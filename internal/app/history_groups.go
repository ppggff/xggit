package app

import (
	"fmt"
	"strconv"
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/searchterm"
)

// Transient Shift selection belongs to one page and one applied condition list.
type termSelection struct {
	scope, key  string
	anchor, end int
	pair        string
}

func (p *page) selectionForTerms(scope string, ts []gitread.HistoryTerm) termSelection {
	v := p.termSelection
	if scope != v.scope || v.key != gitread.EncodeTerms(ts) {
		return termSelection{anchor: -1, end: -1}
	}
	return v
}
func (p *page) selectTerms(target string) (termSelection, error) {
	fields := strings.SplitN(target, ":", 3)
	if len(fields) != 3 {
		return termSelection{}, fmt.Errorf("无效的条件选择")
	}
	scope := fields[1]
	ts := p.query.Terms()
	if scope == "locate" {
		ts, _ = gitread.DecodeTerms(p.historyFind.Pinned)
	} else if scope != "filter" {
		return termSelection{}, fmt.Errorf("未知的条件范围")
	}
	v := p.selectionForTerms(scope, ts)
	switch fields[0] {
	case "mark":
		i, err := searchterm.Index(fields[2], len(ts))
		if err != nil {
			return v, err
		}
		if v.anchor < 0 {
			v.anchor = i
		} else if v.anchor == i && v.end == i {
			return termSelection{}, nil
		}
		v.end = i
		v.pair = ""
	case "pair":
		for _, g := range searchterm.Groups(ts) {
			if g.Target() == fields[2] {
				if v.pair == fields[2] {
					return termSelection{}, nil
				}
				return termSelection{scope, gitread.EncodeTerms(ts), g.First, g.Last, g.Target()}, nil
			}
		}
		return v, fmt.Errorf("分组已变化")
	default:
		return v, fmt.Errorf("未知的条件选择")
	}
	v.scope, v.key = scope, gitread.EncodeTerms(ts)
	return v, nil
}
func (v termSelection) rangeTarget() string {
	return strconv.Itoa(min(v.anchor, v.end)) + ":" + strconv.Itoa(max(v.anchor, v.end))
}
func (v termSelection) token() string {
	return cmdkernel.Key([]any{v.scope, v.key, v.anchor, v.end, v.pair})
}
