// Package readingcontrol computes Find/GoTo/fold business transitions. Its SDK
// readers are transient calculation engines, never retained UI components.
package readingcontrol

import "xggit/internal/stdreader"

import (
	"encoding/json"
	"fmt"
	"github.com/egoist/mygo/ui/editor"
)

type Request struct {
	Mode, Direction, Line, Folds                  string
	HasLine, HasProjection, AllowFolds            bool
	Query                                         *string
	CaseSensitive, WholeWord, Regexp, InSelection *bool
}

func applyAction(ctl stdreader.ReadingControl, args Request) error {
	r := ctl.SnapshotReading()
	switch args.Mode {
	case "find.open":
		ctl.OpenFind()
	case "find", "find.edit":
		q := r.Find
		if args.Query != nil {
			q = *args.Query
		}
		opts := stdreader.FindOptions{CaseSensitive: r.CaseSensitive, WholeWord: r.WholeWord, Regexp: r.Regex, InSelection: r.InSelection}
		if args.CaseSensitive != nil {
			opts.CaseSensitive = *args.CaseSensitive
		}
		if args.WholeWord != nil {
			opts.WholeWord = *args.WholeWord
		}
		if args.Regexp != nil {
			opts.Regexp = *args.Regexp
		}
		if args.InSelection != nil {
			opts.InSelection = *args.InSelection
		}
		if args.Mode == "find.edit" {
			ctl.EditFind(q, opts)
		} else {
			ctl.ConfigureFind(q, opts)
		}
	case "find.move", "find.close", "find.all":
		if (args.Mode == "find.move" || args.Mode == "find.all") && args.Query != nil && *args.Query != r.Find {
			ctl.EditFind(*args.Query, stdreader.FindOptions{CaseSensitive: r.CaseSensitive, WholeWord: r.WholeWord, Regexp: r.Regex, InSelection: r.InSelection})
			r = ctl.SnapshotReading()
		}
		if !r.FindOpen && args.Mode != "find.move" {
			return fmt.Errorf("请先打开文件内查找")
		}
		if args.Mode == "find.all" {
			ctl.SelectAllFind()
		} else if args.Mode == "find.close" {
			ctl.CloseFind()
		} else if args.Direction == "previous" {
			ctl.FindPrevious()
		} else {
			ctl.FindNext()
		}
	case "goto":
		var line *string
		if args.Line != "" || args.HasLine {
			line = &args.Line
		}
		ctl.ConfigureGoTo(line)
	case "goto.apply", "goto.close":
		if args.Mode == "goto.apply" && (args.Line != "" || args.HasLine) {
			ctl.ConfigureGoTo(&args.Line)
			r = ctl.SnapshotReading()
		}
		if !r.GoToOpen {
			return fmt.Errorf("请先打开跳行输入")
		}
		if args.Mode == "goto.close" {
			ctl.CloseGoTo()
		} else if !ctl.ApplyGoTo() {
			return fmt.Errorf("跳行草稿无效，请输入行[:列]或相对行")
		}
	default:
		return fmt.Errorf("未知阅读操作")
	}
	return nil
}

// Apply evaluates a reader action in a transient calculation state. No native
// component, owner, callback or execution resource is retained by this package.
func Apply(control stdreader.ReadingControl, state *stdreader.State, args Request) error {
	if args.Mode == "folds.set" {
		if !args.AllowFolds || state == nil || args.Folds == "" || !args.HasProjection {
			return fmt.Errorf("折叠范围需要原命令编辑正文合同")
		}
		var ranges [][]int
		if err := json.Unmarshal([]byte(args.Folds), &ranges); err != nil || ranges == nil {
			return fmt.Errorf("折叠范围需要 JSON 数组")
		}
		reading := control.SnapshotReading()
		reading.Folds = nil
		seen := map[[2]int]bool{}
		for _, item := range ranges {
			if len(item) != 2 || item[0] < 0 || item[1] <= item[0] || item[1] >= control.LineCount() {
				return fmt.Errorf("折叠范围超出原正文")
			}
			fold := [2]int{item[0], item[1]}
			if seen[fold] {
				return fmt.Errorf("折叠范围重复")
			}
			seen[fold] = true
			reading.Folds = append(reading.Folds, fold)
		}
		state.RestoreReading(reading)
		return nil
	}
	if args.Mode != "find.seed" && args.Mode != "find.selection" {
		return applyAction(control, args)
	}
	if state == nil {
		return fmt.Errorf("此原生查找操作需要命令阅读正文")
	}
	command := editor.UseSelectionForFind
	if args.Mode == "find.selection" {
		command = editor.FindInSelection
	}
	state.Run(command)
	if args.Mode == "find.selection" {
		control.FindMatches()
	}
	return nil
}
