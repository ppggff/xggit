package themeedit

import (
	"fmt"
	"maps"
	"strings"
)

// Environment contains data only. The application supplies render-derived
// palette defaults; the planner cannot reach the renderer or writable owner.
type Environment struct {
	Applied, SettingsTheme, CopyLabel string
	SettingsOpen                      bool
	Saved                             map[string]Definition
	Resolved                          map[string]Definition
	Palettes                          map[string]Palette
	Groups                            map[string]string
}

type Request struct {
	ID, Target, Name, Role, Color, Group, Direction, Query, NewID string
	QuerySet, ModifiedSet, ModifiedOnly, Visible                  bool
}

type Plan struct {
	Editor                           State
	Applied, SettingsTheme           string
	SettingsVisible                  bool
	Saved                            map[string]Definition
	Persist, NewSession, ResetScroll bool
}

func RequiresEditor(id string) bool {
	return id != "theme.select" && id != "theme.editor" && id != "theme.duplicate" && id != "theme.apply" && id != "theme.delete"
}

func Prepare(current State, env Environment, req Request) (Plan, error) {
	v := Plan{Editor: CloneState(current), Applied: env.Applied, SettingsTheme: env.SettingsTheme, SettingsVisible: env.SettingsOpen}
	if env.Saved != nil {
		v.Saved = map[string]Definition{}
	}
	for id, t := range env.Saved {
		t.Colors = maps.Clone(t.Colors)
		v.Saved[id] = t
	}
	e := &v.Editor
	palette := env.Palettes[e.Draft.Base]
	savedTheme := func(id string) (Definition, bool) {
		t, ok := env.Saved[id]
		if !ok || t.ID != id || !strings.HasPrefix(id, "custom:") || Validate(t, env.Palettes[t.Base]) != nil {
			return Definition{}, false
		}
		if resolved, ok := env.Resolved[id]; ok {
			t = resolved
		}
		return t, true
	}
	if RequiresEditor(req.ID) && !e.Open {
		return Plan{}, fmt.Errorf("请先打开主题编辑器")
	}
	selectRole := func(id string) error {
		if _, ok := e.Draft.Colors[id]; !ok {
			return fmt.Errorf("未知主题颜色：%s", id)
		}
		e.Role, e.Hex, e.Error = id, e.Draft.Colors[id], ""
		return nil
	}
	edit := func(name, role, color string) error {
		if name != "" {
			e.Draft.Name = name
		}
		if role != "" {
			if err := ValidateColor(color); err != nil {
				return err
			}
			if _, ok := palette.Defaults[role]; !ok {
				return fmt.Errorf("未知主题颜色：%s", role)
			}
			e.Draft.Colors[role] = strings.ToLower(color)
		}
		if err := Validate(e.Draft, palette); err != nil {
			return err
		}
		if role != "" {
			_ = selectRole(role)
			for _, r := range palette.Roles {
				if r.ID == role {
					e.Group = r.Group
					break
				}
			}
		}
		e.Error = ""
		return nil
	}
	closeEditor := func() { v.SettingsVisible = e.ReturnSettings; *e = State{}; v.NewSession = true }
	switch req.ID {
	case "theme.editor", "theme.duplicate":
		duplicate := req.ID == "theme.duplicate"
		if req.Target == "" && e.Open && duplicate {
			e.Draft.ID = ""
			e.Draft.Name += " · " + env.CopyLabel
			e.Error = ""
			break
		}
		explicitDark := req.Target == "builtin:dark"
		target := req.Target
		if explicitDark {
			target = ""
		}
		if target == "" && e.Open && !duplicate && !explicitDark {
			break
		}
		if target == "" && !explicitDark {
			target = env.Applied
		}
		t, saved := savedTheme(target)
		if !saved {
			p, ok := env.Palettes[target]
			if !ok {
				return Plan{}, fmt.Errorf("主题不存在")
			}
			t = Definition{Version: 1, Name: p.Name + " · " + env.CopyLabel, Base: target, Colors: maps.Clone(p.Defaults)}
		}
		t = Clone(t)
		if duplicate {
			t.ID = ""
			if saved {
				t.Name += " · " + env.CopyLabel
			}
		}
		*e = State{Open: true, Preview: true, ReturnSettings: env.SettingsOpen || e.ReturnSettings, Draft: t, Role: "ui.Background", Group: "界面", Hex: t.Colors["ui.Background"]}
		v.SettingsVisible = false
		v.NewSession = true
	case "theme.filter":
		if req.QuerySet {
			e.Query = req.Query
		}
		if req.ModifiedSet {
			e.ModifiedOnly = req.ModifiedOnly
		}
		v.ResetScroll = true
	case "theme.role.select":
		if err := selectRole(req.Role); err != nil {
			return Plan{}, err
		}
	case "theme.role.move":
		roles := Visible(*e, palette)
		if len(roles) == 0 {
			break
		}
		next := 0
		for i, r := range roles {
			if r.ID == e.Role {
				next = i + 1
				if req.Direction == "previous" {
					next = i - 1
				}
				break
			}
		}
		_ = selectRole(roles[max(0, min(len(roles)-1, next))].ID)
	case "theme.group":
		group, ok := env.Groups[req.Group]
		if !ok {
			return Plan{}, fmt.Errorf("主题分组不存在")
		}
		e.Group, e.Query = group, ""
		currentInGroup, first := false, ""
		for _, r := range palette.Roles {
			if r.Group == group {
				if first == "" {
					first = r.ID
				}
				if r.ID == e.Role {
					currentInGroup = true
				}
			}
		}
		if !currentInGroup && first != "" {
			_ = selectRole(first)
		}
		v.ResetScroll = true
	case "theme.edit":
		if err := edit(req.Name, req.Role, req.Color); err != nil {
			return Plan{}, err
		}
	case "theme.reset":
		if req.Role != "" {
			color, ok := palette.Defaults[req.Role]
			if !ok {
				return Plan{}, fmt.Errorf("未知主题颜色：%s", req.Role)
			}
			if err := edit("", req.Role, color); err != nil {
				return Plan{}, err
			}
		} else {
			e.Error = ""
			e.Draft.Colors = maps.Clone(palette.Defaults)
			e.Hex = palette.Defaults[e.Role]
		}
	case "theme.preview":
		e.Preview = req.Visible
	case "theme.cancel":
		closeEditor()
	case "theme.save":
		if err := Validate(e.Draft, palette); err != nil {
			return Plan{}, err
		}
		if err := ValidateColor(e.Hex); err != nil {
			return Plan{}, err
		}
		d := Clone(e.Draft)
		if d.ID == "" {
			if len(v.Saved) >= 64 {
				return Plan{}, fmt.Errorf("最多保存 64 个自定义主题")
			}
			if !strings.HasPrefix(req.NewID, "custom:") || len(req.NewID) <= 7 {
				return Plan{}, fmt.Errorf("保存主题缺少稳定身份")
			}
			d.ID = req.NewID
			if _, exists := v.Saved[d.ID]; exists {
				return Plan{}, fmt.Errorf("主题身份已存在")
			}
		}
		if v.Saved == nil {
			v.Saved = map[string]Definition{}
		}
		v.Saved[d.ID], v.Applied, v.Persist = d, d.ID, true
		closeEditor()
		if v.SettingsVisible {
			v.SettingsTheme = d.ID
		}
	case "theme.select":
		if req.Target != "system" {
			if _, ok := env.Palettes[req.Target]; !ok {
				if _, ok := savedTheme(req.Target); !ok {
					return Plan{}, fmt.Errorf("主题不存在")
				}
			}
		}
		// Rebase only a clean settings field. Preserve all editor and dirty form drafts.
		if v.SettingsVisible && v.SettingsTheme == env.Applied {
			v.SettingsTheme = req.Target
		}
		v.Applied, v.Persist = req.Target, true
	case "theme.apply":
		if _, ok := env.Palettes[req.Target]; !ok {
			if _, ok := savedTheme(req.Target); !ok {
				return Plan{}, fmt.Errorf("主题不存在")
			}
		}
		v.Applied, v.Persist = req.Target, true
		closeEditor()
		if v.SettingsVisible {
			v.SettingsTheme = req.Target
		}
	case "theme.delete":
		t, ok := savedTheme(req.Target)
		if !ok {
			return Plan{}, fmt.Errorf("只能删除自定义主题")
		}
		delete(v.Saved, req.Target)
		if v.Applied == req.Target {
			v.Applied = t.Base
		}
		if v.SettingsTheme == req.Target {
			v.SettingsTheme = t.Base
		}
		if e.Draft.ID == req.Target {
			e.Draft.ID = ""
		}
		v.Persist = true
	default:
		return Plan{}, fmt.Errorf("未知主题操作")
	}
	return v, nil
}
