package automation

import (
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestReportVersionProtectsRetainedContentAndListener(t *testing.T) {
	var s *Server
	if s.ReportState() != (ReportState{}) || !errors.Is(s.ClearReport(ReportVersion{}, false, false), ErrReportChanged) {
		t.Fatal("absent service accepted a clear")
	}
	if _, err := s.UsageReportAt(ReportVersion{}); !errors.Is(err, ErrReportChanged) {
		t.Fatal(err)
	}
	dir := t.TempDir()
	open := func() *Server {
		server, err := StartCLI(dir, "aaaa0000-0000-4000-8000-000000000001", "run", testQuery)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(server.Close)
		if err := server.ConfigureReports(true, true); err != nil {
			t.Fatal(err)
		}
		return server
	}
	s = open()
	initial := s.ReportState()
	appendEvent := func(i int) {
		body, err := json.Marshal(usageMessage{s.usage.epoch, UsageEvent{Command: "status", Result: "ok", DurationMS: int64(i)}})
		if err != nil || !s.recordUsage(body).Ready {
			t.Fatal("event rejected", err)
		}
	}
	for i := range UsageLimit {
		appendEvent(i)
	}
	old, visible := s.ReportPreview()
	appendEvent(UsageLimit)
	now := s.ReportState()
	if old.Calls != UsageLimit || now.Calls != old.Calls || old.Version == now.Version || visible.Entries[0].DurationMS != 0 {
		t.Fatal("replacement did not preserve count and change version", old, now)
	}
	if copy, err := s.UsageReportAt(old.Version); !errors.Is(err, ErrReportChanged) || len(copy.Entries) != 0 {
		t.Fatal("copied a changed report", err)
	}
	if err := s.ClearReport(old.Version, old.Usage, old.Feedback); !errors.Is(err, ErrReportChanged) || s.ReportState() != now {
		t.Fatal("cleared newer records", err)
	}
	copy, err := s.UsageReportAt(now.Version)
	if err != nil || copy.Dropped != 1 || copy.Entries[0].DurationMS != 1 || len(copy.Entries) != UsageLimit {
		t.Fatal("fresh copy", err)
	}
	if err := s.ClearReport(now.Version, now.Usage, now.Feedback); err != nil || s.ReportState().Calls != 0 || len(copy.Entries) != UsageLimit {
		t.Fatal("fresh clear", err)
	}
	s.Close()
	if _, err := s.UsageReportAt(s.ReportState().Version); !errors.Is(err, ErrReportChanged) {
		t.Fatal("closed service", err)
	}
	s = open()
	reopened := s.ReportState()
	if initial.Version.Revision != reopened.Version.Revision || initial.Version.Listener == reopened.Version.Listener || !errors.Is(s.ClearReport(initial.Version, initial.Usage, initial.Feedback), ErrReportChanged) {
		t.Fatal("another service with the same revision inherited an old clear")
	}
}

func TestUsageRetentionIsolationAndLateReports(t *testing.T) {
	dir := t.TempDir()
	s, err := StartCLI(dir, "aaaa0000-0000-4000-8000-000000000001", "run", testQuery)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	toggle := func(on bool) Discovery {
		t.Helper()
		if err := s.SetUsageRecording(on); err != nil {
			t.Fatal(err)
		}
		d, err := ReadDiscoveryFile(DiscoveryPath(dir))
		if err != nil || d.Token != s.info.Token || on != (d.UsageEpoch != "") {
			t.Fatal(err)
		}
		return d
	}
	d := toggle(true)
	record := func(n int) {
		b, _ := json.Marshal(usageMessage{d.UsageEpoch, UsageEvent{Command: "PRIVATE_PATH", Comparison: "PRIVATE_REF", Issue: "PRIVATE_ISSUE", Resource: "PRIVATE_RESOURCE", Result: "PRIVATE_MESSAGE", DurationMS: int64(n)}})
		s.recordUsage(b)
	}
	if (*Server)(nil).ReportState().Version != (ReportVersion{}) {
		t.Fatal("missing server has a report")
	}
	for i := range UsageLimit + 7 {
		before := s.ReportState().Version
		record(i)
		if before == s.ReportState().Version {
			t.Fatal("new entry kept the previous revision", i)
		}
	}
	revision := s.ReportState().Version
	toggle(true)
	if revision != s.ReportState().Version {
		t.Fatal("unchanged configuration invalidated the report")
	}
	r := s.UsageReport()
	b, _ := json.Marshal(r)
	if strings.Contains(string(b), "PRIVATE") || strings.Contains(string(b), d.UsageEpoch) || r.Dropped != 7 || len(r.Entries) != UsageLimit || r.Entries[0].DurationMS != 7 || r.Entries[UsageLimit-1].DurationMS != UsageLimit+6 {
		t.Fatal("report not bounded or sanitized")
	}
	r.Entries[0].Command = "mutated"
	if s.UsageReport().Entries[0].Command != "unknown" {
		t.Fatal("shared a mutable entry")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 25 {
				record(i)
				s.UsageReport()
			}
		}()
	}
	toggle(false)
	next := toggle(true)
	wg.Wait()
	revision = s.ReportState().Version
	ReportUsage(t.Context(), d, UsageEvent{Command: "status", Result: "ok"})
	if s.ReportState().Version != revision {
		t.Fatal("obsolete delivery replaced the current report")
	}
	if n := s.ReportState().Calls; n != 0 {
		t.Fatal("previous period was retained")
	}
	ReportUsage(t.Context(), next, UsageEvent{Command: "status", Result: "ok"})
	if n := s.ReportState().Calls; n != 1 {
		t.Fatal("new period failed")
	}
	s.Close()
	if state := s.ReportState(); state.Usage || state.Calls != 0 {
		t.Fatal("close did not clear usage")
	}
}
