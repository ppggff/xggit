package historyrow

import (
	"fmt"
	"time"

	"xggit/internal/gitread"
)

type Format struct {
	English                                                       bool
	Missing, Author, Committer, AuthorTime, CommitTime, OrderHint string
}

func (f Format) RelativeTime(stamp int64, now time.Time) string {
	if f.English {
		if stamp == 0 {
			return "Time not recorded"
		}
		seconds := now.Unix() - stamp
		future := seconds < 0
		if future {
			seconds = -seconds
		}
		if seconds < 60 {
			if future {
				return "In a moment"
			}
			return "Just now"
		}
		for _, u := range []struct {
			size int64
			name string
		}{{365 * 86400, "year"}, {30 * 86400, "month"}, {86400, "day"}, {3600, "hour"}, {60, "minute"}} {
			if seconds >= u.size {
				n := seconds / u.size
				unit := u.name
				if n != 1 {
					unit += "s"
				}
				if future {
					return fmt.Sprintf("in %d %s", n, unit)
				}
				return fmt.Sprintf("%d %s ago", n, unit)
			}
		}
	}

	if stamp == 0 {
		return "未记录时间"
	}
	seconds := now.Unix() - stamp
	ending := "前"
	if seconds < 0 {
		seconds = -seconds
		ending = "后"
	}
	if seconds < 60 {
		if ending == "后" {
			return "片刻后"
		}
		return "刚刚"
	}
	for _, unit := range []struct {
		size int64
		name string
	}{{365 * 86400, "年"}, {30 * 86400, "个月"}, {86400, "天"}, {3600, "小时"}, {60, "分钟"}} {
		if seconds >= unit.size {
			return fmt.Sprintf("%d%s%s", seconds/unit.size, unit.name, ending)
		}
	}
	return "刚刚"
}
func (f Format) Person(co gitread.Commit) string {

	identity := func(name, email string) string {
		if name == "" {
			name = f.Missing
		}
		if email != "" {
			name += " <" + email + ">"
		}
		return name
	}
	if co.SummaryOnly {
		return f.Author + identity(co.Author, "")
	}
	id := co.Identity()
	return f.Author + identity(co.Author, id.Email) + f.Committer + identity(id.Committer, id.CommitterEmail)
}
func (f Format) Date(co gitread.Commit, now time.Time) string {

	date := func(stamp int64) string {
		if stamp == 0 {
			return f.Missing
		}
		return time.Unix(stamp, 0).Format("2006-01-02 15:04:05 -07:00") + " · " + f.RelativeTime(stamp, now)
	}
	if co.SummaryOnly {
		return f.AuthorTime + date(co.Time)
	}
	return f.AuthorTime + date(co.Time) + f.CommitTime + date(co.Identity().CommitTime) + f.OrderHint
}
