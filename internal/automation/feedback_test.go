package automation

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"testing"
)

func TestReportPublicationFailureRespectsCollectionLifetimes(t *testing.T) {
	original := reportPeriods{epoch: "usage", feedbackEpoch: "feedback"}
	log := usageLog{
		reportPeriods: original, entries: []UsageEvent{{CallID: "linked"}}, total: UsageLimit + 1,
		feedback: []Feedback{{CallID: "linked", Problem: "first"}}, feedbackSeen: map[feedbackKey]struct{}{{problem: "first"}: {}},
	}
	refused := errors.New("cannot publish")
	var offered reportPeriods
	fail := func(p reportPeriods) error { offered = p; return refused }
	retry := func(p reportPeriods) error { offered = p; return nil }
	if err := log.configure(true, true, true, fail); !errors.Is(err, refused) || offered.epoch == original.epoch || offered.feedbackEpoch == original.feedbackEpoch {
		t.Fatal("clear did not try to replace both periods")
	}
	if log.reportPeriods != original || log.revision != 0 || len(log.entries) != 1 || log.total != UsageLimit+1 ||
		len(log.feedbackSeen) != 1 || len(log.feedback) != 1 || log.feedback[0].CallID != "linked" {
		t.Fatal("publication failure partially cleared the report")
	}
	if err := log.configure(false, true, false, fail); !errors.Is(err, refused) || log.epoch != "" || log.feedbackEpoch != original.feedbackEpoch ||
		log.total != 0 || len(log.entries) != 0 || len(log.feedbackSeen) != 1 || len(log.feedback) != 1 || log.feedback[0].CallID != "" || log.revision != 1 {
		t.Fatal("revoking usage must remove only calls and their links")
	}
	offered = reportPeriods{}
	if err := log.configure(false, true, false, retry); err != nil || offered != log.reportPeriods || log.unpublished || log.revision != 1 {
		t.Fatal("retry must publish the retained period without replacing it")
	}
	if err := log.configure(true, false, false, fail); !errors.Is(err, refused) || log.reportPeriods != (reportPeriods{}) || len(log.feedback) != 0 || log.feedbackSeen != nil {
		t.Fatal("failed switch started usage or retained revoked feedback")
	}
}

func TestReportRevocationRetriesUnpublishedPeriods(t *testing.T) {
	dir := t.TempDir()
	s, err := StartCLI(dir, "aaaa0000-0000-4000-8000-000000000001", "run", testQuery)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SetUsageRecording(true); err != nil {
		t.Fatal(err)
	}
	file := DiscoveryPath(dir)
	// A failed opt-out stops the live collector immediately. The same options
	// must still republish when the original endpoint becomes available.
	if err := os.Rename(file, file+".held"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetUsageRecording(false); err == nil {
		t.Fatal("missing endpoint")
	}
	if state := s.ReportState(); state.Usage || state.Calls != 0 {
		t.Fatal("revoked collector remained live")
	}
	if err := os.Rename(file+".held", file); err != nil {
		t.Fatal(err)
	}
	if err := s.SetUsageRecording(false); err != nil {
		t.Fatal(err)
	}
	if current, err := ReadDiscoveryFile(file); err != nil || current.UsageEpoch != "" {
		t.Fatal("revocation was not published on retry")
	}
}

// recordTestUsage puts a call into the report as its listener does.
func recordTestUsage(s *Server, epoch string) Response {
	b, _ := json.Marshal(usageMessage{epoch, UsageEvent{Command: "status", Result: "ok"}})
	return s.recordUsage(b)
}

func TestReportClearCannotReenableOrReplaceAnotherListener(t *testing.T) {
	dir := t.TempDir()
	const instance = "aaaa0000-0000-4000-8000-000000000001"
	s, err := StartCLI(dir, instance, "first", testQuery)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SetUsageRecording(true); err != nil {
		t.Fatal(err)
	}
	file := DiscoveryPath(dir)
	d, err := ReadDiscoveryFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if r := recordTestUsage(s, d.UsageEpoch); !r.Ready {
		t.Fatal(r.Error)
	}
	observed, before := s.ReportPreview()
	if len(before.Entries) != 1 || s.ClearReport(observed.Version, true, true) == nil || s.ReportState() != observed {
		t.Fatal("stale clear changed the collection settings")
	}
	other, err := StartCLI(dir, instance, "second", testQuery)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if err := s.ClearReport(observed.Version, true, false); err == nil || !reflect.DeepEqual(before, s.UsageReport()) || s.ReportState() != observed {
		t.Fatal("old listener changed its report")
	}
	if now, err := ReadDiscoveryFile(file); err != nil || now.Run != "second" {
		t.Fatal("replaced the new listener")
	}
	s.Close()
	if s.SetUsageRecording(true) == nil {
		t.Fatal("closed listener restarted recording")
	}
}

func TestFeedbackRetentionAndEpochs(t *testing.T) {
	dir := t.TempDir()
	s, err := StartCLI(dir, "aaaa0000-0000-4000-8000-000000000001", "run", testQuery)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	discovery := func(err error) Discovery {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		d, err := ReadDiscoveryFile(DiscoveryPath(dir))
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := discovery(s.ConfigureReports(true, true))
	events := func(i int) json.RawMessage {
		b, _ := json.Marshal(feedbackMessage{d.FeedbackEpoch, Feedback{Kind: "unclear", Problem: fmt.Sprint("Problem ", i)}})
		return b
	}
	const count = 1000
	start := s.ReportState().Version
	for i := range count {
		if r := s.recordFeedback(events(i)); r.Error != nil {
			t.Fatal(r.Error)
		}
	}
	saved := s.ReportState().Version
	if r := s.recordFeedback(events(0)); r.Error != nil || string(r.Data) != `{"status":"duplicate","localOnly":true}` {
		t.Fatal("first report was forgotten", r)
	}
	if start == saved || saved != s.ReportState().Version {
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
	if r := recordTestUsage(s, d.UsageEpoch); !r.Ready {
		t.Fatal(r.Error)
	}
	if next := discovery(s.ConfigureReports(true, false)); next.UsageEpoch != d.UsageEpoch || next.FeedbackEpoch != "" {
		t.Fatal("coupled settings")
	}
	if r := s.UsageReport(); len(r.Entries) != 1 || len(r.Feedback) != 0 {
		t.Fatal(r)
	}
	reopened := discovery(s.ConfigureReports(true, true))
	if r := s.recordFeedback(events(77)); r.Error == nil {
		t.Fatal("accepted stale feedback")
	}
	d = reopened
	if r := s.recordFeedback(events(0)); r.Error != nil || len(s.UsageReport().Feedback) != 1 {
		t.Fatal("disabled period retained deduplication state")
	}
	next := discovery(s.ClearReport(s.ReportState().Version, true, true))
	if r := recordTestUsage(s, d.UsageEpoch); r.Error == nil || r.Error.Code != "recording_disabled" {
		t.Fatal("accepted usage of a cleared period", r)
	}
	if r := s.UsageReport(); len(r.Entries) != 0 || len(r.Feedback) != 0 || next.UsageEpoch == d.UsageEpoch {
		t.Fatal("late report")
	}
	d = next
	if r := s.recordFeedback(events(0)); r.Error != nil || len(s.UsageReport().Feedback) != 1 {
		t.Fatal("clear retained deduplication state")
	}
}
