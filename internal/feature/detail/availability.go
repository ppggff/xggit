package detail

// Conditions separates the applied selection from work in flight. A new
// file selection may replace a pending one; zooming the layout needs no read.
type Conditions struct {
	Readable, Restoring, NeedsCommit, Focused, Working bool
	HasFile, HasSides, Notice, Busy, FileBusy          bool
}

func (c Conditions) Disabled(id string) string {
	if !c.Readable || c.Restoring {
		return "当前页面不支持此阅读操作"
	}
	if c.NeedsCommit && !(id == "layout.detail" && c.Focused) {
		return "请先选择提交"
	}
	switch id {
	case "detail.mode":
		if c.Working {
			return "工作区使用暂存范围切换"
		}
	case "file.side":
		if !c.HasFile || !c.HasSides {
			return "请先加载可切换版本的文件"
		}
	case "file.view":
		if !c.HasFile || c.Notice {
			return "请先加载可查看的文件"
		}
	}
	if id != "layout.detail" && (c.Busy || id != "file.select" && c.FileBusy) {
		return "请等待读取完成"
	}
	return ""
}
