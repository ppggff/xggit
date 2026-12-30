package panels

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

type SettingsRequest struct {
	Target string `json:"target,omitempty"`
}
type CloseRequest struct {
	ProjectionToken string `json:"projectionToken,omitempty"`
	Panel           string `json:"panel,omitempty"`
}

type Opening struct {
	panel, section, diagnostic string
}

func (o Opening) Panel() string      { return o.panel }
func (o Opening) Section() string    { return o.section }
func (o Opening) Diagnostic() string { return o.diagnostic }
func (o Opening) Dismiss() []string {
	if o.panel == "about" {
		return nil
	}
	close := []string{"commands"}
	if o.panel == "updates" {
		close = append(close, "activity")
	}
	if o.diagnostic != "" {
		close = append(close, "diagnostics")
	}
	return close
}
func settingsUnavailable(h Host, _ feature.Question) string {
	program, _ := h.Checking()
	if program {
		return "请等待 Git 探测结束，或先取消"
	}
	return ""
}
func prepareSettings(h Host, section, source string) (feature.Intent[Host], error) {
	if _, checking := h.Checking(); checking {
		return nil, fmt.Errorf("请等待设置探测完成")
	}
	switch section {
	case "":
		section = "settings"
	case "settings", "drafts":
	default:
		return nil, fmt.Errorf("未知管理分类")
	}
	return h.Open(Opening{panel: "settings", section: section, diagnostic: source})
}
func settings(h Host, args SettingsRequest) (feature.Intent[Host], error) {
	return prepareSettings(h, args.Target, "")
}
func logSettings(h Host, _ struct{}) (feature.Intent[Host], error) {
	return prepareSettings(h, "", "diagnostics.settings")
}
func operations(h Host, _ struct{}) (feature.Intent[Host], error) {
	return h.Open(Opening{panel: "operations"})
}
func logOperations(h Host, _ struct{}) (feature.Intent[Host], error) {
	return h.Open(Opening{panel: "operations", diagnostic: "diagnostics.operations"})
}
func ssh(h Host, _ struct{}) (feature.Intent[Host], error) { return h.Open(Opening{panel: "ssh"}) }
func updates(h Host, _ struct{}) (feature.Intent[Host], error) {
	return h.Open(Opening{panel: "updates"})
}
func about(h Host, _ struct{}) (feature.Intent[Host], error)             { return h.Open(Opening{panel: "about"}) }
func closePanel(h Host, args CloseRequest) (feature.Intent[Host], error) { return h.Close(args) }

type OpenState struct {
	Panel       string
	Section     string
	SettingsKey string
	SSHKey      string
	Form        *feature.PanelSummary
}

func (v OpenState) Shown(before feature.PanelSummary) feature.PanelSummary {
	next := before
	next.Visible = true
	if v.Panel == "settings" {
		next.Mode = v.Section
	}
	if v.SettingsKey != "" {
		next.SettingsSession++
		next.Key = v.SettingsKey
	}
	switch v.Panel {
	case "operations", "updates", "about", "commands", "ssh":
		if !before.Visible {
			next.Session++
		}
	}
	if v.Panel == "ssh" {
		next.Key = v.SSHKey
	}
	// A prefilled command supplies values only. It cannot reopen, close
	// or replace the session established by the window transition above.
	if form := v.Form; form != nil {
		next.CommandID, next.Key = form.CommandID, form.Key
		next.Fields, next.Bytes = form.Fields, form.Bytes
	}
	return next
}

func (v CloseRequest) Closed(before feature.PanelSummary, sshKey string) feature.PanelSummary {
	next := before
	next.Visible = false
	switch v.Panel {
	case "notification":
		next.Key = ""
	case "activity", "operations", "updates", "about", "commands", "command-library", "message":
		if before.Visible {
			next.Session++
		}
	case "export-notice":
		next.Key = cmdkernel.Key("")
		next.Bytes = 0
	case "settings":
		if before.Visible || before.ProbeRunning {
			next.SettingsSession++
		}
		if before.ProbeRunning {
			next.ProbeRunning = false
			next.ProbeGeneration++
		}
	case "ssh":
		if before.Visible {
			next.Session++
			next.Key = sshKey
		}
	}
	return next
}
