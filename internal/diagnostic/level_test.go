package diagnostic

import "testing"

func TestOutcomeLevelsAndCaptureThresholds(t *testing.T) {
	tests := []struct {
		kind, result string
		code         int
		level        string
	}{
		{"git", "ok", 0, "INFO"}, {"git", "running", -1, "INFO"}, {"git", "canceled", -1, "INFO"}, {"app", "shutdown", -1, "INFO"},
		{"git", "exit", 1, "INFO"}, {"git", "exit", 0, "INFO"}, {"git", "exit", 128, "ERROR"}, {"app", "exit", 1, "ERROR"},
		{"git", "error", -1, "ERROR"}, {"git", "object-unavailable", -1, "ERROR"}, {"git", "git-not-found", -1, "ERROR"},
		{"git", "timeout", -1, "WARN"}, {"git", "limit", -1, "WARN"}, {"app", "interrupted", -1, "WARN"}, {"app", "unobserved", -1, "WARN"},
	}
	for _, test := range tests {
		e := Entry{Kind: test.kind, Result: test.result, ExitCode: test.code}
		if level := Level(e); level != test.level {
			t.Fatal(e, level, test.level)
		}
		for _, threshold := range []string{"off", "error", "warn", "info", "debug"} {
			c := Defaults()
			c.Level = threshold
			want := threshold != "off" && (threshold == "debug" || threshold == "info" || test.level == "ERROR" || threshold == "warn" && test.level == "WARN")
			if c.permits(e) != want {
				t.Fatal(e, threshold, want)
			}
		}
	}
}
