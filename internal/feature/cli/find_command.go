package cli

import (
	"encoding/json"
	"fmt"
	"strconv"
	"xggit/internal/automation"
	"xggit/internal/cmdexec"
	"xggit/internal/collaboration"
)

func HistoryCommand(repo, page string, r *automation.UIFindRequest, generation uint64, action func() string, cancel func() HistoryInput) (string, HistoryInput, error) {
	args := HistoryInput{Repository: repo, Page: page}
	if r.Scope == "background" {
		args.Mode, args.Generation = r.Action, strconv.FormatUint(generation, 10)
		return "history.background", args, nil
	}
	id := "history.find"
	filter := r.Scope == "filter"
	if filter {
		id = "history.search"
	}
	switch r.Action {
	case "mode":
		args.Mode = r.Mode
	case "next", "previous":
		args.Direction = r.Action
	case "convert":
		id, args.Mode = "history.search", "convert"
	case "cancel", "retry":
		if filter {
			if r.Action == "cancel" {
				if action() != "cancel" {
					return "", args, fmt.Errorf("没有进行中的筛选")
				}
				return "task.cancel", cancel(), nil
			}
			return "page.query.retry", args, nil
		}
		args.Mode = r.Action
	case "clear":
		if filter {
			return "history.filters.clear", args, nil
		}
		args.Mode = "clear"
	case "set":
		if r.Query != nil {
			args.Mode, args.Query = "set", r.Query
			break
		}
		args.Mode, args.Query = "expression", r.Expr
		if filter {
			args.Mode = "set"
		}
	default:
		// Indices are relative to the effective terms returned by ui state.
		// Only the formal command resolves them against its admitted page.
		args.Scope, args.Mode, args.Target = "effective", r.Action, r.Target
		args.Query, args.Join = r.Expr, r.Join
		if args.Mode == "add" {
			args.Mode = "append"
		}
	}
	return id, args, nil
}

type HistoryInput struct {
	cmdexec.Empty
	Job        string  `json:"job,omitempty"`
	Generation string  `json:"generation,omitempty"`
	Scope      string  `json:"scope,omitempty"`
	Mode       string  `json:"mode,omitempty"`
	Direction  string  `json:"direction,omitempty"`
	Repository string  `json:"repository,omitempty"`
	Page       string  `json:"page,omitempty"`
	Target     string  `json:"target,omitempty"`
	Join       string  `json:"join,omitempty"`
	Query      *string `json:"query,omitempty"`
}

type findInput struct {
	cmdexec.Empty
	Mode       string  `json:"mode,omitempty"`
	Direction  string  `json:"direction,omitempty"`
	Repository string  `json:"repository,omitempty"`
	Page       string  `json:"page,omitempty"`
	Query      *string `json:"query,omitempty"`
}

type FindSite struct {
	Repository                         func() string
	Page, Availability, Token          string
	History, Todo, Comparison, Enabled bool
}

func (v FindSite) InputPending(todo, table func() bool) bool {
	if v.Todo {
		return todo()
	}
	return table()
}

type FindPlan struct {
	ID        string
	Arguments json.RawMessage
}

// Resolve only a command and its original arguments. Execution and the
// authoritative search validation are shared with the native controls.
func (site FindSite) PlanFind(r automation.UIRequest, wait bool, pending func() bool, history func(*automation.UIFindRequest) (string, HistoryInput, error)) (FindPlan, automation.Response) {
	if !site.History || site.Comparison || site.Todo {
		if r.Find.Scope != "" || r.Find.Expr != nil || r.Find.Action != "set" && r.Find.Action != "mode" && r.Find.Action != "next" && r.Find.Action != "previous" {
			return FindPlan{}, Error("unsupported_page")
		}
	}
	if site.Availability != "available" {
		return FindPlan{}, Error(site.Availability)
	}
	if site.Token != r.View {
		return FindPlan{}, Error("view_changed")
	}
	if pending() {
		return FindPlan{}, Error("input_in_progress")
	}
	find := r.Find
	if (site.Todo || site.Comparison) && (find.Action == "next" || find.Action == "previous") && !site.Enabled {
		return FindPlan{}, Error("locate_disabled")
	}
	var command FindPlan
	if !site.Todo && !site.Comparison {
		id, args, err := history(find)
		if err != nil {
			return FindPlan{}, Failure("invalid_arguments", err)
		}
		if args.Direction != "" && wait {
			args.Mode = "step"
		}
		command.ID, command.Arguments = id, cmdexec.EncodeArgs(args)
	} else if !site.Todo {
		command.ID = "history.find"
		args := findInput{Repository: site.Repository(), Page: site.Page}
		switch find.Action {
		case "set":
			args.Mode, args.Query = "locate", find.Query
		case "mode":
			args.Mode = find.Mode
		default:
			args.Direction = find.Action
		}
		command.Arguments = cmdexec.EncodeArgs(args)
	} else {
		command.ID = "collaboration.view"
		args := collaboration.Request{Repository: site.Repository(), Page: site.Page}
		switch find.Action {
		case "set":
			args.Kind, args.Target, args.Title = "find-query", "locate", *find.Query
		case "mode":
			args.Kind, args.Target = "find-mode", find.Mode
		default:
			args.Kind, args.Target = "find-move", find.Action
		}
		command.Arguments, _ = json.Marshal(args)
	}

	return command, automation.Response{}
}

func FindFailure(result cmdexec.Result) automation.Response {
	if result.Status != "completed" && result.Status != "accepted" {
		if result.Error != nil {
			return Failure(result.Error.Code, fmt.Errorf("%s", result.Error.Message))
		}
		return Error("execution_failed")
	}
	return automation.Response{}
}
