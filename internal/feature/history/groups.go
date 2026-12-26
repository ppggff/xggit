package history

import (
	"fmt"
	"strconv"
	"strings"

	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/searchterm"
)

// Transient Shift selection belongs to one page and one applied condition list.
type Terms struct {
	Scope, key  string
	Anchor, End int
	Pair        string
}

func (p State) SelectionForTerms(scope string, ts []gitread.HistoryTerm) Terms {
	v := p.termSelection
	if scope != v.Scope || v.key != gitread.EncodeTerms(ts) {
		return Terms{Anchor: -1, End: -1}
	}
	return v
}
func (p State) SelectTerms(target string) (Terms, error) {
	fields := strings.SplitN(target, ":", 3)
	if len(fields) != 3 {
		return Terms{}, fmt.Errorf("无效的条件选择")
	}
	scope := fields[1]
	ts := p.query.Terms()
	if scope == "locate" {
		ts, _ = gitread.DecodeTerms(p.historyFind.Pinned)
	} else if scope != "filter" {
		return Terms{}, fmt.Errorf("未知的条件范围")
	}
	v := p.SelectionForTerms(scope, ts)
	switch fields[0] {
	case "mark":
		i, err := searchterm.Index(fields[2], len(ts))
		if err != nil {
			return v, err
		}
		if v.Anchor < 0 {
			v.Anchor = i
		} else if v.Anchor == i && v.End == i {
			return Terms{}, nil
		}
		v.End = i
		v.Pair = ""
	case "pair":
		for _, g := range searchterm.Groups(ts) {
			if g.Target() == fields[2] {
				if v.Pair == fields[2] {
					return Terms{}, nil
				}
				return Terms{scope, gitread.EncodeTerms(ts), g.First, g.Last, g.Target()}, nil
			}
		}
		return v, fmt.Errorf("分组已变化")
	default:
		return v, fmt.Errorf("未知的条件选择")
	}
	v.Scope, v.key = scope, gitread.EncodeTerms(ts)
	return v, nil
}
func (v Terms) RangeTarget() string {
	return strconv.Itoa(min(v.Anchor, v.End)) + ":" + strconv.Itoa(max(v.Anchor, v.End))
}
func (v Terms) Token() string {
	return cmdkernel.Key([]any{v.Scope, v.key, v.Anchor, v.End, v.Pair})
}
