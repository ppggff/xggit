package automation

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestFeedbackRetentionAndEpochs(t *testing.T) {
	dir := t.TempDir()
	s, err := StartCLI(dir, "aaaa0000-0000-4000-8000-000000000001", "run", testQuery)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	configure := func(usage, feedback, clear bool) Discovery {
		if err := s.ConfigureReports(usage, feedback, clear); err != nil {
			t.Fatal(err)
		}
		d, err := ReadDiscoveryFile(DiscoveryPath(dir))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := configure(true, true, false)
	events := func(i int) json.RawMessage {
		b, _ := json.Marshal(feedbackMessage{d.FeedbackEpoch, Feedback{Kind: "unclear", Problem: fmt.Sprint("Problem ", i)}})
		return b
	}
	const count = 1000
	start := s.ReportRevision()
	for i := range count {
		if r := s.recordFeedback(events(i)); r.Error != nil {
			t.Fatal(r.Error)
		}
	}
	saved := s.ReportRevision()
	if r := s.recordFeedback(events(0)); r.Error != nil || string(r.Data) != `{"status":"duplicate","localOnly":true}` {
		t.Fatal("first report was forgotten", r)
	}
	if start == saved || saved != s.ReportRevision() {
		t.Fatal("only newly accepted feedback should change the report")
	}
	report := s.UsageReport()
	if len(report.Feedback) != count {
		t.Fatal(len(report.Feedback))
	}
	for i, f := range report.Feedback {
		if f.Problem != fmt.Sprint("Problem ", i) {
			t.Fatalf("record %d: %q", i, f.Problem)
		}
	}
	bad, _ := json.Marshal(feedbackMessage{d.FeedbackEpoch, Feedback{Kind: "unexpected", Problem: "xggit://private/git/blob/thing"}})
	if r := s.recordFeedback(bad); r.Error == nil {
		t.Fatal("accepted URI")
	}
	if r := s.recordFeedback(json.RawMessage(`{"extra":"bad"}`)); r.Error == nil {
		t.Fatal("accepted unknown field")
	}
	ReportUsage(t.Context(), d, UsageEvent{Command: "status", Result: "ok"})
	if next := configure(true, false, false); next.UsageEpoch != d.UsageEpoch || next.FeedbackEpoch != "" {
		t.Fatal("coupled settings")
	}
	if r := s.UsageReport(); len(r.Entries) != 1 || len(r.Feedback) != 0 {
		t.Fatal(r)
	}
	reopened := configure(true, true, false)
	if r := s.recordFeedback(events(77)); r.Error == nil {
		t.Fatal("accepted stale feedback")
	}
	d = reopened
	if r := s.recordFeedback(events(0)); r.Error != nil || len(s.UsageReport().Feedback) != 1 {
		t.Fatal("disabled period retained deduplication state")
	}
	next := configure(true, true, true)
	ReportUsage(t.Context(), d, UsageEvent{Command: "status", Result: "ok"})
	if r := s.UsageReport(); len(r.Entries) != 0 || len(r.Feedback) != 0 || next.UsageEpoch == d.UsageEpoch {
		t.Fatal("late report")
	}
	d = next
	if r := s.recordFeedback(events(0)); r.Error != nil || len(s.UsageReport().Feedback) != 1 {
		t.Fatal("clear retained deduplication state")
	}
}
