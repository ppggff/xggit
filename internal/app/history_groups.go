package app

import (
	"fmt"
	"strconv"
	"strings"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
)

// A group's slot is its opening marker on the first term. It distinguishes
// nested groups even when they cover exactly the same range.
type termGroup struct {
	first, last, slot, depth int
	negative                 bool
}

func (g termGroup) target() string { return fmt.Sprintf("%d:%d:%d", g.first, g.last, g.slot) }
func termGroups(terms []gitread.HistoryTerm) []termGroup {
	var groups []termGroup
	var stack []int
	for i, t := range terms {
		for j, op := range t.Open {
			stack = append(stack, len(groups))
			groups = append(groups, termGroup{i, i, j, len(stack), op == '!'})
		}
		for n := 0; n < t.Close && len(stack) > 0; n++ {
			k := len(stack) - 1
			groups[stack[k]].last = i
			stack = stack[:k]
		}
	}
	return groups
}
func parseTermRange(target string, n int) (int, int, error) {
	left, right, ok := strings.Cut(target, ":")
	if !ok {
		right = left
	}
	a, e := termIndex(left, n)
	if e != nil {
		return 0, 0, e
	}
	b, e := termIndex(right, n)
	if e != nil {
		return 0, 0, e
	}
	return min(a, b), max(a, b), nil
}
func wrapTerms(ts []gitread.HistoryTerm, first, last int, negate bool) error {
	if first < 0 || last >= len(ts) || last < first {
		return fmt.Errorf("请选择连续条件")
	}
	groups := termGroups(ts)
	for _, g := range groups {
		if g.first < first && first <= g.last && g.last < last || first < g.first && g.first <= last && last < g.last {
			return fmt.Errorf("不能跨越半个分组，请选中完整分组")
		}
	}
	// If a parent starts on the same term and extends further, insert inside it.
	slot := 0
	for _, g := range groups {
		if g.first == first && g.last > last {
			slot++
		}
	}
	mark := "("
	if negate {
		mark = "!"
	}
	s := ts[first].Open
	ts[first].Open = s[:slot] + mark + s[slot:]
	ts[last].Close++
	return gitread.ValidateTerms(ts)
}
func deleteTerms(ts []gitread.HistoryTerm, a, b int) []gitread.HistoryTerm {
	groups := termGroups(ts)
	join := ts[a].Or
	ts = append(ts[:a], ts[b+1:]...)
	if a < len(ts) {
		// When removing an opening operand, the surviving group inherits
		// the outer join. A sibling after a removed group keeps its own join.
		if a == 0 {
			ts[a].Or = false
		}
		for _, g := range groups {
			if g.first >= a && g.first <= b && g.last > b {
				ts[a].Or = join
				break
			}
		}
	}
	for i := range ts {
		ts[i].Open = ""
		ts[i].Close = 0
	}
	for _, g := range groups {
		if g.first >= a && g.last <= b {
			continue
		}
		if g.first > b {
			g.first -= b - a + 1
		} else if g.first >= a {
			g.first = a
		}
		if g.last > b {
			g.last -= b - a + 1
		} else if g.last >= a {
			g.last = a - 1
		}
		mark := "("
		if g.negative {
			mark = "!"
		}
		ts[g.first].Open += mark
		ts[g.last].Close++
	}
	return ts
}
func changeGroup(ts []gitread.HistoryTerm, mode, target string) ([]gitread.HistoryTerm, error) {
	if mode == "group" {
		a, b, err := parseTermRange(target, len(ts))
		if err != nil {
			return nil, err
		}
		return ts, wrapTerms(ts, a, b, false)
	}
	for _, g := range termGroups(ts) {
		if g.target() != target {
			continue
		}
		s := ts[g.first].Open
		switch mode {
		case "ungroup":
			ts[g.first].Open = s[:g.slot] + s[g.slot+1:]
			ts[g.last].Close--
		case "negate-group":
			mark := "!"
			if g.negative {
				mark = "("
			}
			ts[g.first].Open = s[:g.slot] + mark + s[g.slot+1:]
		case "remove-group":
			ts = deleteTerms(ts, g.first, g.last)
		default:
			return nil, fmt.Errorf("未知分组操作")
		}
		return ts, gitread.ValidateTerms(ts)
	}
	return nil, fmt.Errorf("分组已变化")
}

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
		i, err := termIndex(fields[2], len(ts))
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
		for _, g := range termGroups(ts) {
			if g.target() == fields[2] {
				if v.pair == fields[2] {
					return termSelection{}, nil
				}
				return termSelection{scope, gitread.EncodeTerms(ts), g.first, g.last, g.target()}, nil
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
