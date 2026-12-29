package search

import (
	"errors"
	"xggit/internal/cmdexec"
	"xggit/internal/gitread"
	"xggit/internal/searchcommand"
	"xggit/internal/searchview"

	"github.com/egoist/mygo/ui"
)

func (f Frame) WithControls(loading, restoring bool, field func(string) searchview.Field, icons map[string]*ui.SVG, failed *gitread.Query) Frame {
	f.Values.Disabled = loading || restoring
	f.Values.Query, f.Values.RecordFilter = field("query"), field("search-records")
	f.Icons = make([]searchview.Icon, 0, 8)
	for _, name := range []string{"close", "clock", "up", "down", "new-tab", "toc", "star", "trash"} {
		f.Icons = append(f.Icons, searchview.Icon{Name: name, SVG: icons[name]})
	}

	if failed != nil {
		f.Failed = &Query{Text: failed.Text, Regexp: failed.Regexp}
	}
	return f
}

// MenuCommand checks the original scope before resolving a projected key.
// The execution host consumes it exactly once before running the command.
func MenuCommand(menu map[string]Action, choice searchcommand.MenuChoice, scope, expected string, consumed bool, valid func() bool) (Action, error) {
	if consumed || choice.Scope == "" || choice.Scope != scope || choice.Scope != expected || !valid() {
		return Action{}, errors.New("原搜索菜单已失效")
	}
	action, ok := menu[choice.Key]
	if !ok {
		return Action{}, errors.New("搜索菜单缺少正式命令")
	}
	return action, nil
}

func Acknowledge(executed cmdexec.Result, applied func() bool) searchcommand.SelectionResult {
	result := searchcommand.SelectionResult{Accepted: executed.Status != "rejected" && applied()}
	if executed.Error != nil {
		result.Error = executed.Error.Message
	}
	return result
}
