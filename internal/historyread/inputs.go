package historyread

import (
	"fmt"
	"slices"
	"strings"
	"xggit/internal/gitread"
)

// Inputs are editable history conditions, separate from the last successful Query.
// Preparing an intent never lends out the caller's filter slice.
type Inputs struct {
	Text, Kind, Path, Since, Until string
	Regexp                         bool
	Filters                        []gitread.HistoryFilter
	Draft                          gitread.HistoryFilter
}
type InputChange struct {
	Mode             string
	Text, Kind       string
	TextSet, KindSet bool
	Regexp           bool
	RegexpSet        bool
	Filter           gitread.HistoryFilter
	File             bool
}

func (v Inputs) Clone() Inputs { v.Filters = slices.Clone(v.Filters); return v }
func PrepareInputs(current Inputs, change InputChange) (Inputs, error) {
	next := current.Clone()
	switch change.Mode {
	case "search":
		if change.TextSet {
			next.Text = change.Text
		}
		if change.KindSet {
			next.Kind = change.Kind
		}
		if change.RegexpSet {
			next.Regexp = change.Regexp
		}
	case "add":
		f := change.Filter
		f.Path, f.Since, f.Until = strings.TrimSpace(f.Path), strings.TrimSpace(f.Since), strings.TrimSpace(f.Until)
		if f == (gitread.HistoryFilter{}) {
			return Inputs{}, fmt.Errorf("请至少填写一个路径或时间")
		}
		legacy := gitread.HistoryFilter{Path: next.Path, Since: next.Since, Until: next.Until}
		if change.File {
			legacy.Path = ""
		}
		if legacy != (gitread.HistoryFilter{}) {
			next.Filters = append(next.Filters, legacy)
		}
		if !slices.Contains(next.Filters, f) {
			next.Filters = append(next.Filters, f)
		}
		if !change.File {
			next.Path = ""
		}
		next.Since, next.Until, next.Draft = "", "", gitread.HistoryFilter{}
	case "clear":
		next.Text, next.Kind, next.Regexp = "", "提交", false
		next.Path, next.Since, next.Until = "", "", ""
		next.Filters, next.Draft = nil, gitread.HistoryFilter{}
	default:
		return Inputs{}, fmt.Errorf("missing history input operation")
	}
	return next, nil
}
