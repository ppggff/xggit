package palette

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"xggit/internal/commandschema"
	"xggit/internal/feature"
)

// FormAdjustment reconciles dependent values after all supplied fields have
// passed validation. It never sees a live draft or a restored snapshot.
type FormAdjustment func(before, after map[string]string, submitted map[string]bool)

// FormRequest asks for defaults only when selecting a command and for
// dependent field rules only when there are values to reconcile.
type FormRequest struct {
	Target               string
	Defaults, Adjustment bool
}

// Form definitions never expose an executable handler.
func (w Window) parameters(id string) ([]feature.Parameter, bool) {
	if spec, ok := w.Registry.Lookup(id); ok {
		return spec.Parameters, true
	}
	if e := w.Book.entry(id); e != nil && e.Record != nil {
		return commandschema.Parameters(e.Record.Parameters), true
	}
	return nil, false
}
func form(h Host, args FormArgs) (feature.Intent[Host], error) {
	if h.Closing() {
		return nil, fmt.Errorf("应用正在关闭")
	}
	v, err := h.Window().prepareForm(h, args)
	if err != nil {
		return nil, err
	}
	return h.Coordinate(v)
}
func (w Window) prepareForm(h Host, args FormArgs) (*Change, error) {
	v := &Change{}
	if args.Mode != "select" && args.Mode != "edit" {
		return nil, fmt.Errorf("表单操作无效")
	}
	p := &w.Panel
	if args.ProjectionToken != "" && args.ProjectionToken != p.Summary(w.Run).Token {
		return nil, fmt.Errorf("命令表单已变化，请重新查询")
	}
	selecting := args.Mode == "select"
	target := p.id
	if selecting {
		target = args.Target
	} else if !p.open || args.Target != "" && args.Target != target {
		return nil, fmt.Errorf("目标命令表单已关闭或变化")
	}
	d, ok := w.parameters(target)
	if !ok {
		if selecting {
			return nil, fmt.Errorf("未知表单命令")
		}
		return nil, fmt.Errorf("请选择表单命令")
	}
	if !selecting && len(args.Fields) == 0 {
		return nil, fmt.Errorf("请提供参数草稿")
	}
	if len(args.Fields) > 128 {
		return nil, fmt.Errorf("参数草稿过多")
	}
	base, adjust := h.FormInputs(FormRequest{Target: target, Defaults: selecting, Adjustment: len(args.Fields) > 0})
	if !selecting {
		base = p.values
	}
	values := maps.Clone(base)
	if values == nil {
		values = map[string]string{}
	}
	var prior map[string]string
	if adjust != nil {
		prior = maps.Clone(values)
	}
	seen := map[string]bool{}
	for _, field := range args.Fields {
		if seen[field.Name] {
			return nil, fmt.Errorf("参数草稿重复：%s", field.Name)
		}
		seen[field.Name] = true
		index := slices.IndexFunc(d, func(p feature.Parameter) bool { return p.Name == field.Name })
		if index < 0 {
			return nil, fmt.Errorf("未知草稿参数：%s", field.Name)
		}
		param := d[index]
		if param.Type == "boolean" && (field.Value != "" || param.Required) {
			if field.Value != "true" && field.Value != "false" {
				return nil, fmt.Errorf("布尔草稿需要 true 或 false：%s", field.Name)
			}
		}
		if len(param.Enum) > 0 && field.Value != "" && !slices.Contains(param.Enum, field.Value) {
			return nil, fmt.Errorf("参数草稿选项无效：%s", field.Name)
		}
		values[field.Name] = field.Value
	}
	if adjust != nil {
		adjust(prior, values, seen)
	}
	feature.PanelFact.Set(&v.before, p.Fact())
	feature.PanelFact.Set(&v.after, p.formFact(target, values))
	v.kind, v.changed = "command.form.applied", selecting || p.id != target || !reflect.DeepEqual(p.values, values)
	v.bind = selecting || seen["page"] || seen["repository"]
	v.panel = func(p State) State {
		if selecting {
			p.inputSession++
		}
		p.id, p.values = target, values
		p.formRevision++
		return p
	}
	return v, nil
}

func open(h Host, args OpenArgs) (feature.Intent[Host], error) {
	if h.Closing() {
		return nil, fmt.Errorf("应用正在关闭")
	}
	w := h.Window()
	p, target := w.Panel, args.Target
	operation := args.Operation != ""
	if operation {
		if args.Target != "" || len(args.Fields) != 0 {
			return nil, fmt.Errorf("检查操作记录不能同时指定其它命令或参数")
		}
		id, fields, err := h.Prefill(args.Operation)
		if err != nil {
			return nil, err
		}
		target = id
		args.Target, args.Fields = id, fields
	}
	if target == "" {
		if len(args.Fields) != 0 {
			return nil, fmt.Errorf("预填参数需要命令 ID")
		}
		target = p.id
		if target == "" {
			target = "ui.state"
		}
	}
	v := &Change{}
	if args.Target != "" || p.id != target || p.values == nil {
		var err error
		v, err = w.prepareForm(h, FormArgs{Mode: "select", Target: target, Fields: args.Fields})
		if err != nil {
			return nil, err
		}
	}
	v.open, v.operation = true, operation
	return h.Coordinate(v)
}
