package detail

import (
	"fmt"
	"xggit/internal/cmdkernel"
	"xggit/internal/gitread"
	"xggit/internal/historyread"
)

// MessageRow never reads another page to satisfy a stale address.
func (r MessageRequest) MessageRow(unavailable, restoring bool, lookup func(string) gitread.Commit) (gitread.Commit, bool) {
	if unavailable || restoring || !historyread.FixedRevision(r.Target) {
		return gitread.Commit{}, false
	}
	row := lookup(r.Target)
	return row, row.OID != ""
}

func (v Opening) Check(current cmdkernel.Guard) error {
	if !v.Matches(current) {
		return fmt.Errorf("页面目标已变化，请重新选择")
	}
	return nil
}
func (v Opening) Metadata() (gitread.Commit, bool) {
	if !v.after.commit.SummaryOnly {
		return gitread.Commit{}, false
	}
	return v.after.Commit(), true
}

// CheckMessageControl authorizes the window close only for the registered
// panel.close command. Copy controls need an explicit button event.
func CheckMessageControl(source, command string, registered bool) error {
	if !registered {
		return fmt.Errorf("消息控件缺少正式命令")
	}
	if source == "internal" && command != "panel.close" {
		return fmt.Errorf("未知消息原生关闭来源")
	}
	if source != "button" && source != "internal" {
		return fmt.Errorf("原消息意图已失效")
	}
	return nil
}
