package historyrow

import (
	"testing"
	"time"
)

func TestRelativeTimeUsesTheSuppliedClockAcrossPluralAndDirectionBoundaries(t *testing.T) {
	now := time.Unix(1700000000, 0)
	zh, en := Format{}, Format{English: true}
	if en.RelativeTime(0, now) != "Time not recorded" || zh.RelativeTime(0, now) != "未记录时间" {
		t.Fatal("missing timestamp")
	}
	for _, tc := range []struct {
		delta  int64
		zh, en string
	}{
		{-365 * 86400, "1年前", "1 year ago"}, {-30 * 86400, "1个月前", "1 month ago"},
		{-2 * 86400, "2天前", "2 days ago"}, {-3600, "1小时前", "1 hour ago"},
		{-120, "2分钟前", "2 minutes ago"}, {-60, "1分钟前", "1 minute ago"},
		{-59, "刚刚", "Just now"}, {0, "刚刚", "Just now"}, {59, "片刻后", "In a moment"},
		{60, "1分钟后", "in 1 minute"}, {7200, "2小时后", "in 2 hours"},
	} {
		stamp := now.Unix() + tc.delta
		if a, b := zh.RelativeTime(stamp, now), en.RelativeTime(stamp, now); a != tc.zh || b != tc.en {
			t.Fatalf("relative time at %+d seconds = %q / %q, want %q / %q", tc.delta, a, b, tc.zh, tc.en)
		}
	}
}
