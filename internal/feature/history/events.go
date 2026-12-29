package history

import (
	"fmt"
	"strings"
	"xggit/internal/cmdexec"
	"xggit/internal/historyread"
	"xggit/internal/historyview"
	"xggit/internal/searchterm"
)

type EventInput struct {
	cmdexec.Empty
	ProjectionToken string  `json:"projectionToken,omitempty"`
	Mode            string  `json:"mode,omitempty"`
	Repository      string  `json:"repository,omitempty"`
	Page            string  `json:"page,omitempty"`
	Target          string  `json:"target,omitempty"`
	Path            string  `json:"path,omitempty"`
	Kind            string  `json:"kind,omitempty"`
	Query           *string `json:"query,omitempty"`
	Panel           string  `json:"panel,omitempty"`
	Visible         *bool   `json:"visible,omitempty"`
	Regexp          *bool   `json:"regexp,omitempty"`
	Since           string  `json:"since,omitempty"`
	Until           string  `json:"until,omitempty"`
}

// NativeAction contains the renderer's value proposal. Page addresses, live
// controls and registered menu requests remain in the original frame.
type NativeAction struct {
	Kind                                           historyview.IntentKind
	Scene, Token, Key, Name, Value, Target, Source string
	Enabled                                        bool
}
type EventPlan struct {
	ID                                string
	Input                             EventInput
	Registered, Continue, EditsFilter bool
}

func RecognizesInput(meta *historyview.Values, key string) bool {
	return key == meta.Query.Key || key == meta.Path.Key || key == meta.Since.Key || key == meta.Until.Key || key == meta.RecordFilter.Key
}

func ConfirmedFocus(meta *historyview.Values, consumed, serial uint64, current string) bool {
	if consumed == 0 || consumed != meta.FocusSerial || serial != consumed {
		return false
	}
	expected := meta.FocusField
	if expected == "query" {
		expected = "text"
	}
	return current == expected
}

// Interpret resolves a gesture against the snapshot that actually rendered
// it. Only an ordinary submit needs the latest graph cursor.
func (action NativeAction) Interpret(meta *historyview.Values, model *historyview.Snapshot, cursor func() string) (EventPlan, error) {
	if action.Source != "button" && action.Source != "menu" && action.Source != "shortcut" && action.Source != "internal" {
		return EventPlan{}, fmt.Errorf("未知历史事件来源")
	}
	id := ""
	var args EventInput
	editsFilter := false
	continued := false
	switch action.Kind {
	case historyview.Edit:
		id = "search.input"
		continued = true
		switch action.Name {
		case "query":
			if meta.LocateMode || meta.LocalSearch {
				id = "history.find"
			}
			args.Query = cmdexec.Text(action.Value)
		case "kind":
			if meta.LocateMode {
				id = "history.find"
			}
			if strings.HasPrefix(action.Value, "syntax:") || meta.Expression && action.Value != "ref" && action.Value != "code" && action.Value != "commit" {
				op := strings.TrimPrefix(action.Value, "syntax:")
				if op == action.Value {
					op = searchterm.Alias(searchterm.Kind(op))
				}
				args.Query = cmdexec.Text(searchterm.Insert(meta.Kind, meta.Query.Value, meta.Regexp, op))
				args.Kind = "commit"
				args.Regexp = cmdexec.Bool(false)
			} else {
				args.Kind = action.Value
			}
		case "path", "since", "until":
			args.Target = action.Name
			args.Query = cmdexec.Text(action.Value)
			editsFilter = true
		case "search-records":
			args.Target = "search-records"
			args.Query = cmdexec.Text(action.Value)
		default:
			return EventPlan{}, fmt.Errorf("未知历史输入字段")
		}
	case historyview.Copy:
		if _, ok := model.Index(action.Target); !ok || action.Name != "hash" && action.Name != "message" {
			return EventPlan{}, fmt.Errorf("原提交复制目标无效")
		}
		id = "clipboard.copy"
		args.Kind, args.Target = action.Name, action.Target
	case historyview.Fold:
		if _, ok := model.Index(action.Target); !ok {
			return EventPlan{}, fmt.Errorf("原历史图目标不存在")
		}
		id = "history.fold"
		args.Target = action.Target
		args.ProjectionToken = meta.Projection
		args.Mode = "expand"
		if action.Enabled {
			args.Mode = "collapse"
		}
	case historyview.RecordsPanel:
		id = "layout.panel"
		args.Panel = "search-records"
		args.Visible = cmdexec.Bool(action.Enabled)
	case historyview.Button, historyview.Check, historyview.MenuAction:
		if action.Key == "history-submit" {
			if _, ok := model.Index(action.Target); !ok || meta.ComparisonView == "" && cursor() != action.Target {
				return EventPlan{}, fmt.Errorf("原历史提交已变化")
			}
			if meta.ComparisonView != "" {
				id, args.Target = "comparison.inspect", action.Target
			} else {
				id = "search.open"
			}
		} else {
			return EventPlan{Registered: true}, nil
		}
	default:
		return EventPlan{}, fmt.Errorf("未知历史意图")
	}
	return EventPlan{ID: id, Input: args, Continue: continued, EditsFilter: editsFilter}, nil

}

// RegisteredInput can suppress an empty submit or include a filter edit from
// this same report. All other controls keep their original command arguments.
func (action NativeAction) RegisteredInput(id string, meta *historyview.Values, draft historyread.Draft, ownFilterDraft bool) (replacement *EventInput, skip bool) {
	if id == "history.search" && meta.Kind != "ref" && meta.Kind != "code" && action.Key == meta.Search.Key && (draft.Text() == "" || draft.Kind() == "组合") {
		return nil, true
	}
	if ownFilterDraft && id == "history.filter.add" {
		filter := draft.Filter()
		return &EventInput{Path: filter.Path, Since: filter.Since, Until: filter.Until}, false
	}

	return nil, false
}
