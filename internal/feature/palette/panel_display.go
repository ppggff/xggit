package palette

import (
	"fmt"
	"xggit/internal/cmdexec"
	"xggit/internal/commandview"
	"xggit/internal/feature"
	"xggit/internal/pagekind"
)

type PanelDisplay struct {
	Panel                            commandview.Panel
	HasRepository, HasPage           bool
	Repository, Path, Title, Caption string
	Text                             func(string) string
}

func (d PanelDisplay) Describe(p State, choices CommandList, result cmdexec.Result) commandview.Panel {
	t := d.Text
	v := d.Panel
	v.CommandID, v.Open, v.Running = p.ID(), p.Open(), result.Status == "accepted"
	v.HasResult, v.Caption = p.JSON() != "", d.Caption
	v.OutputLimited, v.OutputExpanded = p.Limited(), p.Expanded()
	v.Reading = commandview.Reading{X: p.Scroll().X, Y: p.Scroll().Y, Version: p.ReadingVersion()}
	if result.CommandID == "" {
		v.Caption = ""
	}
	if result.Error != nil {
		v.Error = result.Error.Message
	}
	v.Scope = t("应用")
	if d.HasRepository {
		v.Scope = d.Repository + " · " + d.Path
		if d.HasPage {
			v.Scope += " · " + d.Title
		}
	}
	v.Commands = make([]commandview.Choice, 0, choices.Count())
	for i := range choices.Count() {
		id, title, disabled := choices.Choice(i)
		v.Commands = append(v.Commands, panelChoice(id, title, disabled))
	}
	if p.Limited() && !p.Expanded() {
		v.OutputHint = fmt.Sprintf(t("结果较大，仅预览前 %d KiB；复制命令结果可获取完整 JSON（%d 字节）"), PreviewBytes/1024, len(p.JSON()))
	}
	return v
}

func panelChoice(id, title, disabled string) commandview.Choice {
	label := title + " · " + id
	if disabled != "" {
		label += " · " + disabled
	}
	return commandview.Choice{ID: id, Label: label}
}

// FormDisplay reads only visible parameters. A missing definition cannot
// produce an executable request, even if a form for it was restored.
type FormDisplay struct {
	Locale      string
	Translate   func(string, string) string
	Visible     Visibility
	Extra       func(string) string
	List        func() pagekind.List
	Disabled    func(feature.CommandSpec) string
	Lifetime    func(string) string
	Suggestions func(string, string) Candidates
	Label       func(string, string) string
}

func (form FormDisplay) Fill(v *commandview.Panel, p State, d feature.CommandSpec, ok bool) bool {
	t := func(key string) string { return form.Translate(form.Locale, key) }
	if !ok {
		v.CommandLabel, v.Disabled = p.ID(), t("所选命令已不可用")
		return false
	}
	v.CommandLabel = t(d.Title) + " · " + p.ID()
	v.Disabled = form.Disabled(d)

	fields := p.Values()
	for _, param := range d.Parameters {
		show, _, required := fieldRole(param, fields, form.Visible.Shows(param.Name, fields, form.List))
		if !show {
			continue
		}
		field := commandview.Field{Name: param.Name, Kind: param.Type, Label: t(param.Title), Title: t(param.Title), Value: p.Value(param.Name), Lifetime: form.Lifetime("commands/argument/" + param.Name)}
		if required {
			field.Title += " *"
		}
		if form.Extra != nil {
			if label := form.Extra(param.Name); label != "" {
				field.Choices = append(field.Choices, commandview.Choice{ID: "", Label: t(label)})
			}
		}
		for _, choice := range param.Enum {
			field.Choices = append(field.Choices, commandview.Choice{ID: choice, Label: EnumLabel(choice, form.Locale, form.Translate)})
		}
		suggestions := form.Suggestions(p.ID(), param.Name)
		for _, suggestion := range suggestions.IDs {
			label, ok := suggestions.Labels[suggestion]
			if !ok {
				label = form.Label(p.ID(), suggestion)
			}
			field.Suggestions = append(field.Suggestions, commandview.Choice{ID: suggestion, Label: label})
		}
		v.Fields = append(v.Fields, field)
	}

	return true
}
