// Package logconsole prepares value-only console intentions. It has no access
// to UI components, diagnostic storage, executors, or command dispatch.
package logconsole

import "fmt"

type State struct {
	FromOperations bool   `json:"fromOperations"`
	FollowEpoch    uint64 `json:"followEpoch"`
	Open           bool   `json:"open"`
	Epoch          uint64 `json:"epoch"`
	Query          string `json:"query"`
	Source         string `json:"source"`
	Kind           string `json:"kind"`
	Result         string `json:"result"`
	Level          string `json:"level"`
	Repository     string `json:"repository"`
	Operation      string `json:"operation"`
	Action         string `json:"action"`
	Task           string `json:"task"`
	Follow         bool   `json:"follow"`
	Detail         Detail `json:"detail"`
}

type Detail struct {
	Open      bool   `json:"open"`
	Key       string `json:"key"`
	Epoch     uint64 `json:"epoch"`
	Loaded    bool   `json:"loaded"`
	HasOutput bool   `json:"hasOutput"`
	Section   string `json:"section"`
	Wrap      bool   `json:"wrap"`
}

type Patch struct {
	Fields              map[string]string
	Enabled, HasEnabled bool
	Section             string
}

// A record is resolved by its storage owner before preparation. Only metadata
// enters this calculation; the exact detached body stays with that owner.
type Record struct {
	Key             string
	Task, HasOutput bool
}

type Transition struct {
	Before, After            State
	Kind                     string
	ResetDetail, ScrollToEnd bool
}

func StateCommand(id string) bool {
	switch id {
	case "diagnostics.close", "diagnostics.filter", "diagnostics.filters.clear", "diagnostics.follow", "diagnostics.select", "diagnostics.task", "diagnostics.detail.close", "diagnostics.section", "diagnostics.wrap":
		return true
	}
	return false
}

func Defaults() State {
	return State{Source: "current", Kind: "all", Result: "all", Level: "all", Detail: Detail{Section: "command"}}
}

func clearFilters(s State) State {
	defaults := Defaults()
	s.Query, s.Repository, s.Operation, s.Action, s.Task = "", "", "", "", ""
	s.Source, s.Kind, s.Result, s.Level = defaults.Source, defaults.Kind, defaults.Result, defaults.Level
	return s
}

// Open starts a distinct control lifetime. Operation-linked opening deliberately
// clears conditions; ordinary opening preserves reading and existing filters.
type OpenContext struct {
	Operation, Task string
	FromOperations  bool
}

func Open(before State, origin OpenContext) (Transition, error) {
	v := Transition{Before: before, After: before, Kind: "log.console.opened"}
	if origin.FromOperations && origin.Operation == "" {
		return v, fmt.Errorf("missing originating operation")
	}
	if !origin.FromOperations && (origin.Operation != "" || origin.Task != "") {
		return v, fmt.Errorf("unexpected operation context")
	}
	if origin.FromOperations {
		v.After = clearFilters(before)
		v.After.Source = "all"
		v.After.Detail.Open = false
	}
	v.After.Open = true
	v.After.Epoch++
	v.After.Action, v.After.Task, v.After.FromOperations = origin.Operation, origin.Task, origin.FromOperations
	if before.Open {
		v.Kind = "log.console.refreshed"
	}
	return v, nil
}

func Prepare(id string, before State, patch Patch, record Record) (Transition, error) {
	v := Transition{Before: before, After: before}
	if !StateCommand(id) {
		return v, fmt.Errorf("unknown console state command")
	}
	if id != "diagnostics.close" && !before.Open && !before.Detail.Open {
		return v, fmt.Errorf("console is closed")
	}
	after := &v.After
	switch id {
	case "diagnostics.close":
		v.Kind = "log.console.closed"
		if after.Open || after.Detail.Open {
			after.Epoch++
		}
		after.Open, after.Detail.Open = false, false
	case "diagnostics.filter":
		v.Kind = "log.filters.applied"
		allowed := map[string][]string{"source": {"current", "previous", "all"}, "kind": {"all", "app", "git"}, "result": {"all", "abnormal", "running"}, "level": {"all", "INFO", "WARN", "ERROR"}}
		for field, value := range patch.Fields {
			if choices, ok := allowed[field]; ok {
				valid := false
				for _, choice := range choices {
					valid = valid || value == choice
				}
				if !valid {
					return v, fmt.Errorf("invalid console filter")
				}
			}
			switch field {
			case "source":
				after.Source = value
			case "kind":
				after.Kind = value
			case "result":
				after.Result = value
			case "level":
				after.Level = value
			case "query":
				after.Query = value
			case "repository":
				after.Repository = value
			case "operation":
				after.Operation = value
			case "action":
				after.Action = value
			case "task":
				if value != "" && (record.Key != value || !record.Task) {
					return v, fmt.Errorf("task record does not match")
				}
				after.Task = value
			default:
				return v, fmt.Errorf("unknown console filter")
			}
		}
	case "diagnostics.filters.clear":
		v.Kind = "log.filters.applied"
		v.After = clearFilters(v.After)
	case "diagnostics.follow":
		if !patch.HasEnabled {
			return v, fmt.Errorf("missing follow intention")
		}
		v.Kind = "log.follow.applied"
		after.Follow = patch.Enabled
		v.ScrollToEnd = patch.Enabled
		if patch.Enabled {
			after.FollowEpoch++
		}
	case "diagnostics.select":
		if record.Key == "" {
			return v, fmt.Errorf("missing exact record")
		}
		v.Kind, v.ResetDetail = "log.record.selected", true
		after.Detail.Open, after.Detail.Key, after.Detail.Loaded, after.Detail.HasOutput = true, record.Key, true, record.HasOutput
		after.Detail.Section = "command"
		after.Detail.Epoch++
	case "diagnostics.task":
		if record.Key == "" || !record.Task {
			return v, fmt.Errorf("missing exact task")
		}
		v.Kind = "log.task.applied"
		after.Task, after.Operation = record.Key, ""
	case "diagnostics.detail.close":
		if !before.Detail.Open {
			return v, fmt.Errorf("detail is closed")
		}
		v.Kind = "log.detail.closed"
		after.Detail.Open = false
	case "diagnostics.section":
		if !before.Detail.Open || !before.Detail.Loaded {
			return v, fmt.Errorf("detail is not loaded")
		}
		if patch.Section != "command" && patch.Section != "stdin" && patch.Section != "stdout" && patch.Section != "stderr" {
			return v, fmt.Errorf("invalid detail section")
		}
		v.Kind = "log.section.applied"
		after.Detail.Section = patch.Section
	case "diagnostics.wrap":
		if !before.Detail.Open || !before.Detail.Loaded || !patch.HasEnabled {
			return v, fmt.Errorf("missing loaded detail or wrap intention")
		}
		v.Kind = "log.wrap.applied"
		after.Detail.Wrap = patch.Enabled
	}
	return v, nil
}
