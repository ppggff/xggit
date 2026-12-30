package automation

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"
)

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
	if (*Server)(nil).ReportRevision() != 0 {
		t.Fatal("missing server has a report")
	}
	for i := range UsageLimit + 7 {
		before := s.ReportRevision()
		record(i)
		if before == s.ReportRevision() {
			t.Fatal("new entry kept the previous revision", i)
		}
	}
	revision := s.ReportRevision()
	toggle(true)
	if revision != s.ReportRevision() {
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
	revision = s.ReportRevision()
	ReportUsage(t.Context(), d, UsageEvent{Command: "status", Result: "ok"})
	if s.ReportRevision() != revision {
		t.Fatal("obsolete delivery replaced the current report")
	}
	if _, n := s.UsageState(); n != 0 {
		t.Fatal("previous period was retained")
	}
	ReportUsage(t.Context(), next, UsageEvent{Command: "status", Result: "ok"})
	if _, n := s.UsageState(); n != 1 {
		t.Fatal("new period failed")
	}
	s.Close()
	if on, n := s.UsageState(); on || n != 0 {
		t.Fatal("close did not clear usage")
	}
}
