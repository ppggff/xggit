package history

import (
	"fmt"
	"strings"
	"xggit/internal/searchterm"
)

// ConditionText verifies named conditions against the currently applied
// history. Search and locate expressions use their distinct inputs.
func ConditionText(s State, target string, conditions func() []Condition) (string, error) {
	if target == "expression" || target == "locate-expression" {
		terms := s.Terms()
		if target == "locate-expression" {
			terms = searchterm.Of(s.Find())
		}
		if len(terms) == 0 {
			return "", fmt.Errorf("没有可复制的条件")
		}
		return searchterm.Format(terms), nil
	}
	for _, c := range conditions() {
		if c.Key == target {
			text := c.Label
			if strings.HasPrefix(target, "include:") || strings.HasPrefix(target, "hide:") {
				_, text, _ = strings.Cut(target, ":")
			}
			if text != "" {
				return text, nil
			}
			break
		}
	}
	return "", fmt.Errorf("历史条件已变化")
}
