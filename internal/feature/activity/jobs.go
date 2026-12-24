package activity

// Job is a running task as queries and the panel show it.
type Job struct {
	Action     string   `json:"action,omitempty"`
	Identity   string   `json:"identity"`
	Icon       string   `json:"icon"`
	Name       string   `json:"name"`
	Owner      string   `json:"owner,omitempty"`
	Title      string   `json:"title"`
	Generation uint64   `json:"generation"`
	Context    string   `json:"context,omitempty"`
	Cancel     *Request `json:"cancel,omitempty"`
}

// titles are the message keys of the tasks that the panel lists. The logs and
// background statistics have views of their own.
var titles = map[string]string{
	"open-repository":    "读取仓库",
	"choose-repository":  "打开仓库…",
	"export":             "正在导出…",
	"git-configuration":  "探测本地 Git",
	"ssh-probe":          "测试 SSH 连接",
	"catalog-management": "仓库管理",
	"switch-worktree":    "切换工作区",
	"locate":             "定位引用或提交",
	"recent-page":        "重新打开最近页面",
	"version-files":      "读取版本文件",
	"submodules":         "读取子模块",
	"page-location":      "定位提交",
	"page-source":        "读取页面来源",
	"references":         "读取引用",
	"history":            "读取历史",
	"detail":             "读取提交详情",
	"commit-info":        "读取完整提交信息",
	"file":               "读取文件",
	"tree":               "读取目录",
	"search-context":     "读取搜索结果",
}

var icons = map[string]string{
	"history": "branch", "references": "branch",
	"detail": "commit", "locate": "commit", "commit-info": "commit",
	"tree": "folder", "version-files": "folder", "open-repository": "folder", "choose-repository": "folder", "catalog-management": "folder",
	"file": "file", "search-result": "search", "ssh-probe": "remote", "export": "export", "updates": "update",
	"switch-worktree": "worktree", "submodules": "worktree", "git-configuration": "settings",
}

// Icon names the picture of a task.
func Icon(name string) string {
	if icon := icons[name]; icon != "" {
		return icon
	}
	return "recent"
}

// Jobs lists the running tasks that have a name for the user.
func Jobs(h Host) []Job {
	out := []Job{}
	for _, t := range h.Tasks() {
		if t.Title == "" {
			title := titles[t.Name]
			if title == "" {
				continue
			}
			if t.Name == "search-context" {
				t.Name = "search-result" // as queries have always called it
			}
			t.Title, t.Icon = h.Text(title), Icon(t.Name)
		}
		out = append(out, Job{Action: t.Action, Identity: t.Identity, Icon: t.Icon, Name: t.Name, Owner: t.Owner, Title: t.Title, Generation: t.Generation, Context: t.Context, Cancel: t.Cancel})
	}
	return out
}

func running(jobs []Job, identity string) bool {
	for _, j := range jobs {
		if j.Identity == identity {
			return true
		}
	}
	return false
}
