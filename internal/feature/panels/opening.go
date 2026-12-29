package panels

import (
	"fmt"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// OpenContext observes only the owners needed by this opening. All keys
// include the target and every panel to be dismissed, in publication order.
type OpenContext struct {
	Panel      func(string) feature.PanelSummary
	Diagnostic func() DiagnosticJobs
	Settings   func() (draft, defaults string)
	SSH        func() string
	Commands   func() (revision uint64, site CommandSite, source string)
	Updates    func() string
}
type DiagnosticJobs struct {
	Read, Live         uint64
	Reading, Following bool
}
type CommandSite struct{ FromPanel, Focus, Open, Loaded bool }

func (o OpenContext) Key(panel string, close []string, store string, sameStore bool) string {
	key := struct {
		Panels                           []feature.PanelSummary
		Draft, Defaults, Source, Catalog string
		Revision                         uint64
		DiagnosticJobs                   string
	}{Panels: make([]feature.PanelSummary, 0, 1+len(close))}
	key.Panels = append(key.Panels, o.Panel(panel))
	for _, id := range close {
		key.Panels = append(key.Panels, o.Panel(id))
		if id == "diagnostics" {
			key.DiagnosticJobs = cmdkernel.Key(o.Diagnostic())
		}
	}
	switch panel {
	case "settings":
		key.Draft, key.Defaults = o.Settings()
	case "ssh":
		key.Draft = o.SSH()
	case "commands":
		var site CommandSite
		key.Revision, site, key.Source = o.Commands()
		key.Catalog = cmdkernel.Key(site)
	case "updates":
		key.Defaults = o.Updates()
	}
	if store != "" {
		key.Catalog += fmt.Sprintf(":operation-store:%s:%t", store, sameStore)
	}
	return cmdkernel.Key(key)
}

// A refreshed settings panel keeps its draft.
func (o Opening) FillSettings(open bool) bool { return o.panel == "settings" && !open }

type OpenEffects struct {
	Before, After feature.PanelSummary
	Form          *cmdkernel.Effect
	ApplyForm     bool
	Catalog       *feature.PanelSummary
	StopCatalog   bool
	Generation    uint64
	Diagnostics   DiagnosticJobs
	Site          CommandSite
}

// Publication couples the exact disclosures to the mounts and follow-up
// work they authorize. A focus that is already pending is retained without
// claiming a second focus effect.
type Publication struct {
	Effects                                                                      []cmdkernel.Effect
	InstallForm, FocusVersions, StopDiagnostics, RefreshOperations, CheckPreview bool
}

// Publication records cancellations before the visible transitions. If the form
// is installed first, the show effect starts at that form's final value.
func (v OpenEffects) Publication(close []string, current func(string) feature.PanelSummary) Publication {
	plan := Publication{CheckPreview: v.After.Panel == "commands", FocusVersions: v.After.Panel == "commands" && v.Site.Open && v.Site.Loaded,
		InstallForm: v.Form != nil && v.ApplyForm, RefreshOperations: v.After.Panel == "operations"}
	var effects []cmdkernel.Effect
	if v.StopCatalog {
		effects = append(effects, RequestCancellation("catalog", v.Generation))
	}
	for _, panel := range close {
		if panel == "diagnostics" {
			plan.StopDiagnostics = true
			if v.Diagnostics.Reading {
				effects = append(effects, RequestCancellation("diagnostic-read", v.Diagnostics.Read))
			}
			if v.Diagnostics.Following {
				effects = append(effects, RequestCancellation("diagnostic-follow", v.Diagnostics.Live))
			}
		}
	}
	if plan.FocusVersions && !v.Site.Focus {
		effects = append(effects, DeferVersionFocus())
	}
	before := v.Before
	if v.Form != nil {
		if plan.InstallForm {
			effects = append(effects, *v.Form)
		}
		before = *feature.PanelFact.In(v.Form.After)
	}
	if effect, changed := Show(before, v.After); changed {
		effects = append(effects, effect)
	}
	for _, panel := range close {
		var replacement *feature.PanelSummary
		if panel == "catalog" {
			replacement = v.Catalog
		}
		if effect, changed := Yield(current(panel), replacement); changed {
			effects = append(effects, effect)
		}
	}
	plan.Effects = effects
	return plan
}

// CheckDismissals checks the original catalog session only when the
// opening will actually dismiss it. Loading an update journal may follow
// only after this check.
func CheckDismissals(close []string, prepared bool, current func() bool) error {
	for _, id := range close {
		if id != "catalog" {
			continue
		}
		if !prepared {
			return fmt.Errorf("缺少目录关闭合同")
		}
		if !current() {
			return fmt.Errorf("目录关闭目标已变化，请重新选择")
		}
	}
	return nil
}
