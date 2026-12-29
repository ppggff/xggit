package panels

import (
	"fmt"
	"time"

	"xggit/internal/cmdkernel"
	"xggit/internal/feature"
)

// CloseContext supplies only the live values needed by the selected panel.
type CloseContext struct {
	Active     func() Record
	AboutToken func() string
	ClosedSSH  func() string
	Text       func(string) string
}

// Closing carries the detached facts that the invoking execution can publish.
type Closing struct {
	Before, After cmdkernel.Target
	Next          feature.PanelSummary
	Modified      bool
	ReadNotice    string
}

func (v CloseRequest) Prepare(before *feature.PanelSummary, live CloseContext) (Closing, error) {
	token := v.ProjectionToken
	var sshKey string
	switch v.Panel {
	case "notification":
		if !before.Visible || token == "" || token != before.Key {
			return Closing{}, fmt.Errorf("原通知已变化")
		}
	case "about":
		if token != "" && token != live.AboutToken() {
			return Closing{}, fmt.Errorf("%s", live.Text("原关于面板已变化"))
		}
	case "export-notice":
		if token != "" {
			if active := live.Active(); active.Kind != "exported" || active.ID != token {
				return Closing{}, fmt.Errorf("原通知已变化")
			}
		}
	case "ssh":
		if before.Visible {
			sshKey = live.ClosedSSH()
		}
	}
	after := v.Closed(*before, sshKey)
	plan := Closing{Next: after, Modified: *before != after}
	if v.Panel == "export-notice" {
		plan.ReadNotice = token
	}
	feature.PanelFact.Set(&plan.Before, before)
	feature.PanelFact.Set(&plan.After, &after)
	return plan, nil
}

func (n State) NoticeSummary(now time.Time) *feature.PanelSummary {
	active := n.Active(now)
	return &feature.PanelSummary{Panel: "notification", Key: active.ID, Visible: active.ID != ""}
}
func ExportSummary(path string) *feature.PanelSummary {
	return &feature.PanelSummary{Panel: "export-notice", Visible: path != "", Key: cmdkernel.Key(path), Bytes: len(path)}
}

// CloseAfter applies companion dismissals in their original order and
// stops at the first failure on the invoking execution.
func CloseAfter(commands, navigator bool, closePanel func(string) error) error {
	if commands {
		if err := closePanel("commands"); err != nil {
			return err
		}
	}
	if navigator {
		return closePanel("command-library")
	}
	return nil
}
