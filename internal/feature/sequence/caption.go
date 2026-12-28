package sequence

import (
	"fmt"
	"xggit/internal/cmdexec"
)

func ResultCaption(result cmdexec.Result, title string, known bool, replay Replay, tr func(string) string) string {
	name := result.CommandID

	if known {
		name = tr(title)
	}
	if run, ok := result.Data.(Run); ok {
		if label := replay.Label(); label != "" {
			name = tr(label) + " · " + run.Name
		} else if UserCommand(result.CommandID) {
			name = run.Name
		}
	}
	status := StatusLabel(result.Status)
	if result.Status == "rejected" {
		status = "未执行"
	}
	if status == "" {
		status = result.Status
	}
	return name + " · " + tr(status)
}

func (run Run) PanelProgress(t func(string) string) (caption, id string, running bool) {
	return fmt.Sprintf(t("%s · %d / %d"), t(StatusLabel(run.Status)), run.Completed, run.Total), run.RequestID, run.Status == "accepted"
}
