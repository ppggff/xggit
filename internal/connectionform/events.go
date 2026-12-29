package connectionform

import (
	"encoding/json"
	"fmt"
	"slices"

	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
)

// Events belongs to a single native report. The original scene and tokens
// stay frozen. Only a completed, continuing command advances the live tokens.
type Events struct {
	scene           string
	drawn, expected Tokens
	selected        string
}

func Begin(model connectionview.Snapshot, current func() error) (Events, error) {
	if err := current(); err != nil {
		return Events{}, err
	}
	v := model.Values()
	t := Tokens{Panel: v.PanelToken, Draft: v.DraftToken}
	return Events{scene: v.Scene, drawn: t, expected: t}, nil
}

func InputKeys(model connectionview.Snapshot, extra []string) []string {
	keys := slices.Clone(extra)
	for _, field := range model.Fields() {
		if field.InputKey != "" {
			keys = append(keys, field.InputKey)
		}
	}
	return keys
}

func RecordReading(r connectionview.Reading, apply func(connectionview.Reading) error) error {
	if apply == nil {
		return fmt.Errorf("无效仓库管理阅读状态")
	}
	return apply(r)
}

type Dispatch struct {
	Command, Source, Job string
	Arguments            json.RawMessage
	Cancel, Continues    bool
}

func (e *Events) Next(action connectionui.Action, tokens func() Tokens, order func(Tokens, connectionui.Action) (Order, error)) (Dispatch, error) {
	if action.Scene != e.scene || action.PanelToken != e.drawn.Panel || action.DraftToken != e.drawn.Draft {
		return Dispatch{}, fmt.Errorf("连接表单已变化")
	}
	if action.Source != "button" && action.Source != "menu" && action.Source != "internal" {
		return Dispatch{}, fmt.Errorf("未知连接事件来源")
	}
	if now := tokens(); now.Panel != e.expected.Panel {
		return Dispatch{}, fmt.Errorf("仓库管理已变化，请重新查询")
	} else if now.Draft != e.expected.Draft {
		return Dispatch{}, fmt.Errorf("连接草稿已变化，请重新查询")
	}
	// Only an activation of the same row may follow its selection.
	if e.selected != "" && (action.Kind != connectionview.ActivateRow || action.Value != e.selected) {
		return Dispatch{}, fmt.Errorf("选择后旧编辑器事件已失效")
	}
	if action.Kind == connectionview.CancelJob {
		return Dispatch{Cancel: true, Job: action.Value}, nil
	}
	v, err := order(e.expected, action)
	if err != nil {
		return Dispatch{}, err
	}
	if action.Kind == connectionview.SelectRow {
		e.selected = action.Value
	}
	data, err := json.Marshal(v.Arguments)
	if err != nil {
		return Dispatch{}, err
	}
	return Dispatch{Command: v.Command, Source: action.Source, Arguments: data, Continues: v.Continues}, nil
}
func (e *Events) Advance(v Dispatch, status string, tokens func() Tokens) bool {
	if !v.Continues || status != "completed" {
		return false
	}
	e.expected = tokens()
	return true
}
