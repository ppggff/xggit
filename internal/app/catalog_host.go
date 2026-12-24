package app

import (
	"fmt"
	"math"
	"strconv"

	"github.com/egoist/mygo/ui"

	"xggit/internal/cmdexec"
	"xggit/internal/connectionform"
	"xggit/internal/connectionui"
	"xggit/internal/connectionview"
	"xggit/internal/feature/connections"
)

func (a *App) welcome(c *ui.Context) {
	frame := a.welcomeFrame(c)
	report := a.connectionComponent().Welcome(c, frame.model)
	if err := a.consumeConnectionReport(frame, report); err != nil {
		a.error = err.Error()
	}
}

func (a *App) installCatalogReading(version uint64, r connectionview.Reading) error {
	if r.Version != version || r.X < 0 || r.Y < 0 || r.Position.Row < 0 || r.Position.Offset < 0 || math.IsNaN(float64(r.X)) || math.IsNaN(float64(r.Y)) || math.IsInf(float64(r.X), 0) || math.IsInf(float64(r.Y), 0) || math.IsNaN(r.Position.Offset) || math.IsInf(r.Position.Offset, 0) {
		return fmt.Errorf("无效仓库管理阅读状态")
	}
	a.catalog.panel.Position = r.Position
	a.catalog.panel.ScrollX, a.catalog.panel.ScrollY = r.X, r.Y
	return nil
}

// noteCatalogResult keeps what the management window tells about its last command.
func (a *App) noteCatalogResult(result cmdexec.Result) {
	panel := &a.catalog.panel
	panel.interactionError, panel.interactionRequest = "", ""
	if result.Status == "accepted" {
		panel.interactionRequest = result.RequestID
	}
	if result.Error != nil && result.Status != "canceled" {
		panel.interactionError = result.Error.Message
	}
}

func hasConnectionRow(rows []connectionview.Row, id string) bool {
	for _, row := range rows {
		if row.ID == id {
			return true
		}
	}
	return false
}

func (a *App) welcomeOrder(v connectionview.Values, rows []connectionview.Row) func(connections.Tokens, connectionui.Action) (connections.Order, error) {
	return func(tokens connections.Tokens, action connectionui.Action) (connections.Order, error) {
		order := connections.Order{Arguments: map[string]any{}}
		switch action.Kind {
		case connectionview.EditField:
			if action.Name != "path" {
				return order, fmt.Errorf("未知连接字段")
			}
			order.Command, order.Continues = "repo.draft", true
			order.Arguments = map[string]any{"target": "local", "fields": []cmdexec.FormField{{Name: action.Name, Value: action.Value}}, "projectionToken": tokens.Draft}
		case connectionview.OpenLocal:
			order.Command, order.Arguments["path"] = "repo.open", a.pathInput
		case connectionview.OpenCatalog:
			order.Command = "catalog.open"
		case connectionview.OpenRecentLocal:
			if v.Available || !hasConnectionRow(rows, action.Value) {
				return order, fmt.Errorf("最近仓库已变化")
			}
			order.Command, order.Arguments["path"] = "repo.open", action.Value
		case connectionview.ActivateRow:
			if !hasConnectionRow(rows, action.Value) {
				return order, fmt.Errorf("仓库候选已变化")
			}
			order.Command = "catalog.activate"
			order.Arguments = map[string]any{"repository": action.Value, "projectionToken": tokens.Panel}
		default:
			return order, fmt.Errorf("仓库管理入口无效")
		}
		return order, nil
	}
}

func (a *App) catalogEdit(w catalogWindow, token string, action connectionui.Action) (connections.Order, error) {
	fields := []connectionform.Value{{Name: action.Name, Value: action.Value}}
	if action.Kind == connectionview.ChooseSavedSSH {
		var ok bool
		if fields, ok = w.servers[action.Value]; !ok {
			return connections.Order{}, fmt.Errorf("原连接候选已失效")
		}
	} else {
		known := false
		for _, field := range w.fields {
			known = known || field.Name == action.Name
		}
		if !known {
			return connections.Order{}, fmt.Errorf("未知连接字段")
		}
	}
	v := w.values
	order := connections.Order{Command: "catalog.draft", Arguments: map[string]any{"repository": v.Target, "projectionToken": token}, Continues: true}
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

// resolveCatalogOrder says what a control of the management window asks for.
func (a *App) resolveCatalogOrder(w catalogWindow, tokens connections.Tokens, action connectionui.Action) (connections.Order, error) {
	v := w.values
	refuse := func(reason string) (connections.Order, error) { return connections.Order{}, fmt.Errorf("%s", reason) }
	args := map[string]any{"projectionToken": tokens.Panel}
	ask := func(id string) (connections.Order, error) {
		return connections.Order{Command: id, Arguments: args}, nil
	}
	about := func(id string) (connections.Order, error) {
		args["repository"] = v.Target
		return ask(id)
	}
	switch action.Kind {
	case connectionview.EditField, connectionview.ChooseSavedSSH:
		return a.catalogEdit(w, tokens.Draft, action)
	case connectionview.ActivateRow:
		if !hasConnectionRow(w.rows, action.Value) || v.ProfileKind != "" {
			return refuse("仓库候选已变化")
		}
		args["repository"] = action.Value
		return ask("catalog.activate")
	case connectionview.BrowseCatalogPath:
		if v.ProfileKind != "" || v.Target == "" {
			return refuse("仓库草稿目标无效")
		}
		args["mode"] = "catalog"
		return about("repo.browse")
	case connectionview.CloseCatalog:
		args["visible"] = false
		return ask("catalog.open")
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
		target := "new"
		if action.Kind == connectionview.SelectRow {
			target = action.Value
			if !hasConnectionRow(w.rows, target) {
				return refuse("列表候选已变化")
			}
		}
		order := connections.Order{Command: "catalog.select", Arguments: args, Continues: action.Kind == connectionview.SelectRow}
		if v.ProfileKind != "" {
			order.Command = "catalog.profile.select"
			args["kind"], args["target"] = v.ProfileKind, target
		} else {
			args["repository"] = target
		}
		return order, nil
	case connectionview.FollowReference, connectionview.SelectSource:
		if !w.sources[action.Value] {
			return refuse("来源候选已变化")
		}
		args["repository"] = action.Value
		if action.Kind == connectionview.FollowReference {
			args["mode"] = "repositories"
		}
		return ask("catalog.select")
	case connectionview.UseSource:
		if !w.sources[action.Value] {
			return refuse("来源候选已变化")
		}
		ref, ok := a.catalog.store.Snapshot().Resolve(v.Target)
		if !ok {
			return refuse("仓库来源不存在")
		}
		args["repository"], args["target"] = ref.EntryID, action.Value
		return ask("repo.source.select")
	case connectionview.SaveRepository, connectionview.SaveAndOpenRepository:
		if v.ProfileKind != "" {
			return refuse("仓库草稿目标无效")
		}
		key, d := a.catalogDraftValue(v.Target)
		if key == "new" {
			args = catalogDraftArguments(&d)
			args["open"], args["projectionToken"] = action.Kind == connectionview.SaveAndOpenRepository, tokens.Panel
			return ask("catalog.add")
		}
		if catalogTargetKey(d) != d.Baseline {
			args = catalogDraftArguments(&d)
			args["repository"], args["projectionToken"] = key, tokens.Panel
			return ask("repo.source.configure")
		}
		args["repository"], args["name"], args["group"], args["favorite"] = key, d.Name, d.Group, d.Favorite
		return ask("catalog.edit")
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
	case connectionview.ConfigureProfile, connectionview.ProbeProfile, connectionview.RemoveProfile:
		return connections.ProfileOrder(v, a.profileDraftValue(v.ProfileKind, v.Target), tokens, action)
	}
	return refuse("未知连接语义事件")
}
