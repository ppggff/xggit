package cli

import (
	"xggit/internal/automation"
	"xggit/internal/collaboration"
	"xggit/internal/filebodyview"
)

func BodyMarks(groups []MarkGroup, contentRead bool) []filebodyview.Mark {
	var marks []filebodyview.Mark
	for i, group := range groups {
		for _, item := range group.Items {
			t := item.Target
			switch {
			case t.Kind == "file-body":
				marks = append(marks, filebodyview.Mark{Number: item.Number, Region: true, Layer: i})
			case t.Start > 0 && contentRead:
				marks = append(marks, filebodyview.Mark{Number: item.Number, Side: t.Side, Start: t.Start, End: t.End, Layer: i})
			}
		}
	}
	return marks
}

func markVisibility(item MarkItem, statuses []filebodyview.MarkStatus) string {
	if item.Target.Kind == "todo-panel" {
		return "visible"
	}
	for _, status := range statuses {
		if status.Number == item.Number {
			return status.Visibility
		}
	}
	return "pending_paint"
}

func TodoMarkLayers(groups []MarkGroup) []int {
	var layers []int
	for i, group := range groups {
		for _, item := range group.Items {
			if item.Target.Kind == "todo-panel" {
				layers = append(layers, i)
			}
		}
	}
	return layers
}

func (group MarkGroup) Projection(matches, contentRead bool, live ActorCheck, painted func() []filebodyview.MarkStatus) automation.Response {
	group = group.detached()
	var statuses []filebodyview.MarkStatus
	checked := false
	active := matches && group.live(live)
	for i := range group.Items {
		item := &group.Items[i]
		item.Visibility = "target_changed"
		if active && (item.Target.Start == 0 || contentRead) {
			if !checked && item.Target.Kind != "todo-panel" {
				statuses, checked = painted(), true
			}
			item.Visibility = markVisibility(*item, statuses)
		}
	}
	if group.Actor.ClientID == collaboration.LocalCLI {
		return ObjectOK(Data{"status": "current", "group": struct {
			MarkGroup
			GroupID uint64 `json:"groupId"`
		}{group, group.Number}})
	}
	return Response(map[string]any{"schemaVersion": 1, "status": "current", "group": group}, true)
}

func Regions(instance, repo, view string, todo, hidden, source, diff bool) []ViewTarget {
	targets := make([]ViewTarget, 0, 2)
	if todo {
		targets = append(targets, ViewTarget{Kind: "todo-panel", Ref: RegionRef(instance, repo, view, "todo-panel")})
	} else if !hidden && (source || diff) {
		targets = append(targets, ViewTarget{Kind: "file-body", Ref: RegionRef(instance, repo, view, "file-body")})
	}
	return targets
}
