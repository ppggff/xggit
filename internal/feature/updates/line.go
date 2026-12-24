package updates

import (
	"fmt"

	"xggit/internal/buildinfo"
)

// Line is what the state of the updates comes to in one line.
type Line struct {
	Text     string
	Error    string
	Progress float64 // of a download whose size is known
	Sized    bool
	Restart  bool // a new version waits for one
}

func (u *Engine) Line(h Host, text func(key string) string) Line {
	return u.Summary(h).line(u.Offers(), text)
}

func (v Summary) line(offered bool, text func(key string) string) Line {
	l := Line{Error: v.Error, Text: text("当前版本") + " · " + buildinfo.Version, Restart: v.SwapOnExit || v.Phase == "installed" && v.Version != buildinfo.Version}
	switch {
	case v.Checking:
		l.Text = text("正在检查更新…")
	case v.Installing:
		l.Text = text("正在备份与下载更新…")
		if l.Sized = v.Total > 0; l.Sized {
			l.Text = fmt.Sprintf(text("已下载 %.1f / %.1f MiB"), float64(v.Downloaded)/(1<<20), float64(v.Total)/(1<<20))
			l.Progress = min(1, float64(v.Downloaded)/float64(v.Total))
			if v.Downloaded >= v.Total {
				l.Text = text("正在校验并安装，请稍候…")
			}
		}
	case v.SwapOnExit:
		l.Text = text("更新已准备，退出后安装") + " · " + v.Version
	case l.Restart:
		l.Text = text("更新已安装，重启后使用") + " · " + v.Version
	case offered:
		l.Text = v.AvailableVersion + " · " + text("可用版本")
	}
	if v.CancelRequested {
		l.Text = text("已请求取消，请等待更新事务结算")
	}
	return l
}
