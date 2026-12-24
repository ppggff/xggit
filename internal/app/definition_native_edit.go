package app

import "xggit/internal/stdreader"

import (
	"fmt"
	"math"
	"reflect"

	"github.com/egoist/mygo/ui/editor"
	"xggit/internal/cmdexec"
)

// Reading accompanying a source edit is a value payload of that exact edit,
// never a borrowed native editor or a generic snapshot-install capability.
type definitionSourceReading struct {
	Identity string
	Reading  stdreader.ReadingState
}

func (a *App) prepareDefinitionSourceFields(current, next *definitionDraft, args cmdexec.Args) (bool, error) {
	var source, reading string
	hasSource, hasReading := false, false
	for _, field := range args.Fields {
		switch field.Name {
		case "source":
			if hasSource {
				return true, fmt.Errorf("重复的定义字段")
			}
			source, hasSource = field.Value, true
		case "reading":
			if hasReading {
				return true, fmt.Errorf("重复的定义字段")
			}
			reading, hasReading = field.Value, true
		}
	}
	if !hasSource && !hasReading {
		return false, nil
	}
	wantFields := 1
	if hasReading {
		wantFields++
	}
	if !hasSource || len(args.Fields) != wantFields {
		return true, fmt.Errorf("source 只能与本次编辑的 reading 一起提交")
	}
	if hasReading {
		if args.Target != current.ID || args.ProjectionToken == "" || source == definitionSource(current) {
			return true, fmt.Errorf("附带阅读需要原定义版本及实际源码修改")
		}
		var value definitionSourceReading
		if err := strictDefinitionJSON([]byte(reading), &value); err != nil {
			return true, fmt.Errorf("源码编辑阅读参数无效：%w", err)
		}
		mount, err := a.readerMount(cmdexec.Args{Scope: "definition", Source: current.ID, Target: "source"})
		if err != nil || value.Identity == "" || mount.identity != value.Identity {
			return true, fmt.Errorf("原定义编辑正文已变化")
		}
		if err := validateDefinitionSourceReading(mount.reading, value.Reading, source); err != nil {
			return true, err
		}
		next.Reading = cloneCommandReading(&value.Reading)
	}
	next.Source = &source
	return true, nil
}

func validateDefinitionSourceReading(before, after stdreader.ReadingState, source string) error {
	// Find options/query, GoTo drafts and origin still belong to their commands.
	// Text editing can move native selections, existing search ranges and folds.
	semantic := func(v stdreader.ReadingState) stdreader.ReadingState {
		v.Selections, v.FindScope, v.Folds = nil, nil, nil
		v.X, v.Y, v.AnchorLine, v.AnchorOffset = 0, 0, 0, 0
		return v
	}
	if !reflect.DeepEqual(semantic(before), semantic(after)) || !before.InSelection && len(after.FindScope) != 0 {
		return fmt.Errorf("源码编辑不能替换查找或跳行合同")
	}
	if after.X < 0 || after.Y < 0 || after.AnchorLine < 0 || after.AnchorOffset < 0 || math.IsNaN(float64(after.X)) || math.IsInf(float64(after.X), 0) || math.IsNaN(after.Y) || math.IsInf(after.Y, 0) || math.IsNaN(after.AnchorOffset) || math.IsInf(after.AnchorOffset, 0) {
		return fmt.Errorf("无效源码阅读位置")
	}
	buffer := editor.NewBuffer(source)
	for _, selections := range [][]editor.Selection{after.Selections, after.FindScope} {
		for _, selection := range selections {
			if selection.Anchor < 0 || selection.Head < 0 || selection.Anchor > buffer.Len() || selection.Head > buffer.Len() {
				return fmt.Errorf("无效源码文本选区")
			}
		}
	}
	for _, fold := range after.Folds {
		if fold[0] < 0 || fold[1] <= fold[0] || fold[1] >= buffer.LineCount() {
			return fmt.Errorf("无效源码折叠范围")
		}
	}
	return nil
}
