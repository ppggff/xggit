package panels

import (
	"fmt"
	"time"
)

func Message(record Record, tr func(string) string) string {
	switch record.Kind {
	case "copied":
		return tr("已复制")
	case "exported":
		return fmt.Sprintf(tr("已导出：%s"), record.Message)
	case Update:
		return fmt.Sprintf(tr("xggit %s 可用"), record.Message)
	default:
		return record.Message
	}
}

// NoticeText first considers the historical item. Transient feedback is a
// fallback, except for the acknowledgement of a previous copy.
func NoticeText(s State, target string, now func() time.Time, tr func(string) string) string {
	for _, v := range s.history {
		if v.ID == target {
			if text := Message(v, tr); text != "" {
				return text
			}
			break
		}
	}
	if active := s.Active(now()); target != "" && active.ID == target && active.Kind != "copied" {
		return Message(active, tr)
	}
	return ""
}
