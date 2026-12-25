package catalog

import (
	"fmt"
	"slices"
	"strconv"

	"xggit/internal/cmdexec"
	"xggit/internal/connectionform"
	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
)

func refuse(reason string) (connectionform.Order, error) {
	return connectionform.Order{}, fmt.Errorf("%s", reason)
}

// Order says what a control of the page asks for.
func (w Welcome) Order(tokens connectionform.Tokens, action connectionui.Action) (connectionform.Order, error) {
	listed := hasRow(w.rows, action.Value)
	switch action.Kind {
	case connectionview.EditField:
		if action.Name != "path" {
			return refuse("未知连接字段")
		}
		return connectionform.Order{Command: "repo.draft", Continues: true, Arguments: map[string]any{"target": "local", "fields": []cmdexec.FormField{{Name: action.Name, Value: action.Value}}, "projectionToken": tokens.Draft}}, nil
	case connectionview.OpenLocal:
		return connectionform.Order{Command: "repo.open", Arguments: map[string]any{"path": w.path}}, nil
	case connectionview.OpenCatalog:
		return connectionform.Order{Command: OpenCommand, Arguments: map[string]any{}}, nil
	case connectionview.OpenRecentLocal:
		if w.values.Available || !listed {
			return refuse("最近仓库已变化")
		}
		return connectionform.Order{Command: "repo.open", Arguments: map[string]any{"path": action.Value}}, nil
	case connectionview.ActivateRow:
		if !listed {
			return refuse("仓库候选已变化")
		}
		return connectionform.Order{Command: "catalog.activate", Arguments: map[string]any{"repository": action.Value, "projectionToken": tokens.Panel}}, nil
	}
	return refuse("仓库管理入口无效")
}

// edit is typing into a field, or choosing a server that fills several.
func (d Drawing) edit(token string, action connectionui.Action) (connectionform.Order, error) {
	fields := []connectionform.Value{{Name: action.Name, Value: action.Value}}
	if action.Kind == connectionview.ChooseSavedSSH {
		var ok bool
		if fields, ok = d.servers[action.Value]; !ok {
			return refuse("原连接候选已失效")
		}
	} else if !slices.ContainsFunc(d.fields, func(f connectionview.Field) bool { return f.Name == action.Name }) {
		return refuse("未知连接字段")
	}
	v := d.values
	order := connectionform.Order{Command: "catalog.draft", Arguments: map[string]any{"repository": v.Target, "projectionToken": token}, Continues: true}
	if v.ProfileKind != "" {
		order.Command = "catalog.profile.draft"
		order.Arguments = map[string]any{"kind": v.ProfileKind, "target": v.Target, "projectionToken": token}
	}
	for _, field := range fields {
		if field.Name != "favorite" {
			order.Arguments[field.Name] = field.Value
			continue
		}
		value, err := strconv.ParseBool(field.Value)
		if err != nil {
			return order, err
		}
		order.Arguments[field.Name] = value
	}
	return order, nil
}

// Order says what a control of the window asks for. Saving takes the draft as it
// is now.
func (c *Engine) Order(d Drawing, tokens connectionform.Tokens, action connectionui.Action) (connectionform.Order, error) {
	v, args := d.values, map[string]any{"projectionToken": tokens.Panel}
	ask := func(id string) (connectionform.Order, error) {
		return connectionform.Order{Command: id, Arguments: args}, nil
	}
	about := func(id string) (connectionform.Order, error) {
		args["repository"] = v.Target
		return ask(id)
	}
	switch action.Kind {
	case connectionview.EditField, connectionview.ChooseSavedSSH:
		return d.edit(tokens.Draft, action)
	case connectionview.CloseCatalog:
		args["visible"] = false
		return ask(OpenCommand)
	case connectionview.RevealSelection:
		if !v.Outside {
			return refuse("当前条目已显示")
		}
		args["query"] = ""
		if v.RevealAll {
			args["mode"] = "all"
		}
		return ask("catalog.filter")
	case connectionview.ChangeSection:
		args["mode"] = action.Value
		return ask("catalog.section")
	case connectionview.FilterQuery:
		args["query"] = action.Value
		return ask("catalog.filter")
	case connectionview.FilterMode:
		args["mode"] = action.Value
		return ask("catalog.filter")
	case connectionview.FilterOrder:
		args["sort"] = action.Value
		return ask("catalog.filter")
	case connectionview.NewEntry, connectionview.SelectRow:
		return d.showEntry(args, action)
	case connectionview.FollowReference, connectionview.SelectSource:
		if !d.sources[action.Value] {
			return refuse("来源候选已变化")
		}
		args["repository"] = action.Value
		if action.Kind == connectionview.FollowReference {
			args["mode"] = Repositories
		}
		return ask("catalog.select")
	}
	if action.Kind == connectionview.ActivateRow {
		if v.ProfileKind != "" || !hasRow(d.rows, action.Value) {
			return refuse("仓库候选已变化")
		}
		args["repository"] = action.Value
		return ask("catalog.activate")
	}
	if v.ProfileKind != "" {
		return refuse("仓库草稿目标无效")
	}
	switch action.Kind {
	case connectionview.BrowseCatalogPath:
		if v.Target == "" {
			return refuse("仓库草稿目标无效")
		}
		args["mode"] = "catalog"
		return about("repo.browse")
	case connectionview.UseSource:
		if !d.sources[action.Value] {
			return refuse("来源候选已变化")
		}
		ref, ok := c.Snapshot().Resolve(v.Target)
		if !ok {
			return refuse("仓库来源不存在")
		}
		args["repository"], args["target"] = ref.EntryID, action.Value
		return ask("repo.source.select")
	case connectionview.SaveRepository, connectionview.SaveAndOpenRepository:
		return c.save(v.Target, tokens.Panel, action.Kind == connectionview.SaveAndOpenRepository)
	case connectionview.ActivateRepository:
		return about("catalog.activate")
	case connectionview.MoveRepository:
		args["direction"] = action.Value
		return about("catalog.edit")
	case connectionview.CloseRepository:
		return about("catalog.close")
	case connectionview.ArchiveRepository:
		if v.Outside || action.Source != "menu" || tokens.Panel != v.PanelToken || tokens.Draft != v.DraftToken {
			return refuse("请重新确认归档目标")
		}
		return about("catalog.remove")
	case connectionview.RestoreRepository:
		return about("catalog.restore")
	}
	return refuse("未知连接语义事件")
}

// showEntry shows another entry of the list, or a new one.
func (d Drawing) showEntry(args map[string]any, action connectionui.Action) (connectionform.Order, error) {
	target := NewEntry
	if action.Kind == connectionview.SelectRow {
		target = action.Value
		if !hasRow(d.rows, target) {
			return refuse("列表候选已变化")
		}
	}
	order := connectionform.Order{Command: "catalog.select", Arguments: args, Continues: action.Kind == connectionview.SelectRow}
	if kind := d.values.ProfileKind; kind != "" {
		order.Command = "catalog.profile.select"
		args["kind"], args["target"] = kind, target
	} else {
		args["repository"] = target
	}
	return order, nil
}

// save adds a new repository. For one that is there it changes the source, or
// only what the catalog says about it.
func (c *Engine) save(target, token string, open bool) (connectionform.Order, error) {
	key, d := c.Draft(target)
	args := d.arguments()
	args["projectionToken"] = token
	switch {
	case key == NewEntry:
		args["open"] = open
		return connectionform.Order{Command: "catalog.add", Arguments: args}, nil
	case d.Source() != d.Baseline:
		args["repository"] = key
		return connectionform.Order{Command: "repo.source.configure", Arguments: args}, nil
	}
	return connectionform.Order{Command: "catalog.edit", Arguments: map[string]any{"repository": key, "name": d.Name, "group": d.Group, "favorite": d.Favorite, "projectionToken": token}}, nil
}
