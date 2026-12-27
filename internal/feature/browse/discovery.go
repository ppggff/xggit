package browse

import (
	"fmt"
	"xggit/internal/connectionform"
	"xggit/internal/feature"
	"xggit/internal/gitread"
)

const availableRepositoryOpen feature.AvailabilityID = "repository-open"
const availableSSHOpen feature.AvailabilityID = "ssh-open"

// Discovery pairs the exact browser choice with the address to read. The
// browser checks its token again when handing over to the opening command.
type Discovery struct {
	Choice   Opening
	Location string
	Server   *gitread.SSHConfig
}
type localRequest struct {
	Path  string `json:"path,omitempty"`
	Token string `json:"projectionToken,omitempty"`
}

func openLocal(h Host, r localRequest) (feature.Intent[Host], error) {
	v := Opening{Command: "repo.open", Path: r.Path, Token: r.Token}
	if err := validateChoice(h, v); err != nil {
		return nil, err
	}
	if h.Repositories().Archived(v.Path) {
		return nil, fmt.Errorf("请先恢复已归档条目")
	}
	return h.Repositories().Discover(Discovery{Choice: v, Location: v.Path})
}

func openServer(h Host, v Opening) (feature.Intent[Host], error) {
	v.Command = "repo.ssh.open"
	if err := validateChoice(h, v); err != nil {
		return nil, err
	}
	if v.Path == "" {
		return nil, fmt.Errorf("远程仓库须为绝对路径")
	}
	addr := connectionform.Address{Host: v.Host, User: v.User, Port: v.Port, Path: v.Path, Git: v.Git, Python: v.Python, Adapter: v.Adapter}
	config, location, err := addr.Resolve()
	if err != nil {
		return nil, err
	}
	return h.Repositories().Discover(Discovery{Choice: v, Location: location, Server: &config})
}

func validateChoice(h Host, v Opening) error {
	if v.Token != "" {
		return h.Browser().Validate(h, v)
	}
	return nil
}

func localUnavailable(h Host, _ feature.Question) string {
	if h.Slot().Busy || h.Repositories().Exporting() {
		return "请等待文件对话框结束"
	}
	return ""
}

func serverUnavailable(h Host, _ feature.Question) string {
	if h.Repositories().Opening() {
		return "请等待仓库读取结束，或先取消"
	}
	return ""
}
