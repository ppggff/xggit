package searchterm

import (
	"fmt"
	"strconv"
	"strings"
	"xggit/internal/gitread"
)

// Index reads the position of one of n conditions.
func Index(target string, n int) (int, error) {
	i, err := strconv.Atoi(target)
	if err != nil || i < 0 || i >= n {
		return 0, fmt.Errorf("搜索条件已变化")
	}
	return i, nil
}

func replacementTerm(old, value gitread.HistoryTerm) gitread.HistoryTerm {
	value.Or, value.Exclude, value.Open, value.Close = old.Or, old.Exclude, old.Open, old.Close
	return value
}

// Change edits the list in place and returns it. An error may leave it changed,
// so callers pass a copy.
func Change(terms []gitread.HistoryTerm, mode, target, join string, term gitread.HistoryTerm) ([]gitread.HistoryTerm, error) {
	switch mode {
	case "group", "ungroup", "remove-group", "negate-group":
		return changeGroup(terms, mode, target)
	case "append", "pin":
		if strings.TrimSpace(term.Text) == "" {
			return nil, fmt.Errorf("请输入搜索内容")
		}
		return Append(terms, []gitread.HistoryTerm{term}, false)
	case "replace", "remove", "exclude", "join":
		i, err := Index(target, len(terms))
		if err != nil {
			return nil, err
		}
		switch mode {
		case "replace":
			terms[i] = replacementTerm(terms[i], term)
		case "remove":
			terms = deleteTerms(terms, i, i)
		case "exclude":
			terms[i].Exclude = !terms[i].Exclude
		case "join":
			if i == 0 {
				return nil, fmt.Errorf("首条件没有连接符")
			}
			if join == "" {
				terms[i].Or = !terms[i].Or
			} else {
				terms[i].Or = join == "or"
			}
		}
	default:
		return nil, fmt.Errorf("未知条件操作")
	}
	return terms, gitread.ValidateTerms(terms)
}

// Append combines two complete expressions. Their internal OR
// groups must retain their meaning when joined with AND.
func Append(terms, extra []gitread.HistoryTerm, or bool) ([]gitread.HistoryTerm, error) {
	if len(terms) != 0 {
		if !or {
			for _, set := range [][]gitread.HistoryTerm{terms, extra} {
				if err := groupDisjunction(set); err != nil {
					return nil, err
				}
			}
		}
		extra[0].Or = or
	}
	terms = append(terms, extra...)
	return terms, gitread.ValidateTerms(terms)
}

func groupDisjunction(ts []gitread.HistoryTerm) error {
	depth := 0
	for _, t := range ts {
		if depth == 0 && t.Or {
			return wrapTerms(ts, 0, len(ts)-1)
		}
		depth += len(t.Open) - t.Close
	}
	return nil
}

// A group's slot is its opening marker on the first term. It distinguishes
// nested groups even when they cover exactly the same range.
type Group struct {
	First, Last, Depth int
	Negative           bool
	slot               int
}

// Target names the group to Change.
func (g Group) Target() string { return fmt.Sprintf("%d:%d:%d", g.First, g.Last, g.slot) }

// Groups lists the groups in the order of their opening markers.
func Groups(terms []gitread.HistoryTerm) []Group {
	var groups []Group
	var stack []int
	for i, t := range terms {
		for j, op := range t.Open {
			stack = append(stack, len(groups))
			groups = append(groups, Group{First: i, Last: i, Depth: len(stack), Negative: op == '!', slot: j})
		}
		for n := 0; n < t.Close && len(stack) > 0; n++ {
			k := len(stack) - 1
			groups[stack[k]].Last = i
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
	a, e := Index(left, n)
	if e != nil {
		return 0, 0, e
	}
	b, e := Index(right, n)
	if e != nil {
		return 0, 0, e
	}
	return min(a, b), max(a, b), nil
}

func wrapTerms(ts []gitread.HistoryTerm, first, last int) error {
	if first < 0 || last >= len(ts) || last < first {
		return fmt.Errorf("请选择连续条件")
	}
	groups := Groups(ts)
	for _, g := range groups {
		if g.First < first && first <= g.Last && g.Last < last || first < g.First && g.First <= last && last < g.Last {
			return fmt.Errorf("不能跨越半个分组，请选中完整分组")
		}
	}
	// If a parent starts on the same term and extends further, insert inside it.
	slot := 0
	for _, g := range groups {
		if g.First == first && g.Last > last {
			slot++
		}
	}
	s := ts[first].Open
	ts[first].Open = s[:slot] + "(" + s[slot:]
	ts[last].Close++
	return gitread.ValidateTerms(ts)
}

func deleteTerms(ts []gitread.HistoryTerm, a, b int) []gitread.HistoryTerm {
	groups := Groups(ts)
	join := ts[a].Or
	ts = append(ts[:a], ts[b+1:]...)
	if a < len(ts) {
		// When removing an opening operand, the surviving group inherits
		// the outer join. A sibling after a removed group keeps its own join.
		if a == 0 {
			ts[a].Or = false
		}
		for _, g := range groups {
			if g.First >= a && g.First <= b && g.Last > b {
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
		if g.First >= a && g.Last <= b {
			continue
		}
		if g.First > b {
			g.First -= b - a + 1
		} else if g.First >= a {
			g.First = a
		}
		if g.Last > b {
			g.Last -= b - a + 1
		} else if g.Last >= a {
			g.Last = a - 1
		}
		mark := "("
		if g.Negative {
			mark = "!"
		}
		ts[g.First].Open += mark
		ts[g.Last].Close++
	}
	return ts
}

func changeGroup(ts []gitread.HistoryTerm, mode, target string) ([]gitread.HistoryTerm, error) {
	if mode == "group" {
		a, b, err := parseTermRange(target, len(ts))
		if err != nil {
			return nil, err
		}
		return ts, wrapTerms(ts, a, b)
	}
	for _, g := range Groups(ts) {
		if g.Target() != target {
			continue
		}
		s := ts[g.First].Open
		switch mode {
		case "ungroup":
			ts[g.First].Open = s[:g.slot] + s[g.slot+1:]
			ts[g.Last].Close--
		case "negate-group":
			mark := "!"
			if g.Negative {
				mark = "("
			}
			ts[g.First].Open = s[:g.slot] + mark + s[g.slot+1:]
		case "remove-group":
			ts = deleteTerms(ts, g.First, g.Last)
		default:
			return nil, fmt.Errorf("未知分组操作")
		}
		return ts, gitread.ValidateTerms(ts)
	}
	return nil, fmt.Errorf("分组已变化")
}
