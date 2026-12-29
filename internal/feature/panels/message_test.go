package panels

import (
	"strings"
	"testing"
	"time"
)

func TestCopyNoticePrefersHistoryAndSkipsTheAcknowledgement(t *testing.T) {
	tr := func(x string) string { return x }
	now := time.Unix(123, 0)
	s := State{history: []Record{{ID: "one", Kind: "exported", Message: "file"}}, feedback: Record{ID: "two", Kind: "copied", At: now}}
	if got := NoticeText(s, "one", nil, tr); !strings.Contains(got, "file") {
		t.Fatal(got)
	}
	if got := NoticeText(s, "two", func() time.Time { return now }, tr); got != "" {
		t.Fatal(got)
	}
	if Message(s.feedback, tr) == "" {
		t.Fatal("copy feedback disappeared")
	}
	s.feedback.Kind, s.feedback.Message = Update, "v2"
	if got := NoticeText(s, "two", func() time.Time { return now }, tr); !strings.Contains(got, "v2") {
		t.Fatal(got)
	}
	// The first matching history item wins even when it has no label.
	s.history = []Record{{ID: "two"}, {ID: "two", Message: "stale text"}}
	if got := NoticeText(s, "two", func() time.Time { return now }, tr); got != "xggit v2 可用" {
		t.Fatal(got)
	}
	if Message(Record{Message: "unchanged"}, tr) != "unchanged" {
		t.Fatal("plain notice changed")
	}
}
