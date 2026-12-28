//go:build xggit_log_soak

package logs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
	"xggit/internal/diagnostic"
)

func TestNativeLogSoakFinalReceiptWaitsForWriterAndFailures(t *testing.T) {
	for _, broken := range []bool{false, true} {
		t.Run(map[bool]string{false: "success", true: "writer-failure"}[broken], func(t *testing.T) {
			root := t.TempDir()
			if broken {
				if err := os.Mkdir(filepath.Join(root, "sample.json"), 0700); err != nil {
					t.Fatal(err)
				}
			}
			p := &nativeLogSoak{root: root, writer: make(chan logSoakMessage, 2), writeFailure: make(chan string, 1)}
			go p.writeLoop()
			p.publish("sample.json", map[string]any{"sample": true}, false)
			p.finish(map[string]any{"Complete": true, "Validated": true})
			deadline := time.Now().Add(3 * time.Second)
			for {
				data, err := os.ReadFile(filepath.Join(root, "native-soak-result.json"))
				if err == nil {
					var result struct {
						Validated bool
						Issues    []string
					}
					if err := json.Unmarshal(data, &result); err != nil {
						t.Fatal(err)
					}
					if result.Validated == broken || broken && len(result.Issues) == 0 {
						t.Fatalf("wrong receipt: %s", data)
					}
					if _, err := os.Stat(filepath.Join(root, "control.json")); err != nil {
						t.Fatal("receipt preceded stop request", err)
					}
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("writer never finalized", err)
				}
				time.Sleep(time.Millisecond)
			}
		})
	}
}

func TestProbePhasesUseTheSameDiagnosticCommands(t *testing.T) {
	var e Engine
	e.content.entries = []diagnostic.Entry{{ID: 3, Run: "run", Kind: "app", Operation: "load-history"}, {ID: 7, Run: "run", Detail: &diagnostic.Detail{}}}
	p := &nativeLogSoak{}
	var calls []string
	var filter map[string]string
	var follow struct{ Enabled bool }
	send := func(id string, data json.RawMessage) string {
		calls = append(calls, id)
		switch id {
		case "diagnostics.filter":
			if err := json.Unmarshal(data, &filter); err != nil {
				t.Fatal(err)
			}
		case "diagnostics.follow":
			if err := json.Unmarshal(data, &follow); err != nil {
				t.Fatal(err)
			}
		case "diagnostics.select":
			var value struct{ Target string }
			if json.Unmarshal(data, &value) != nil || value.Target != "run/7" {
				t.Fatal(string(data))
			}
			return "accepted"
		case "diagnostics.filters.clear":
			if string(data) != "{}" {
				t.Fatal(string(data))
			}
		}
		return "completed"
	}
	for phase, want := range []struct{ k, v string }{{"source", "all"}, {"query", "log"}, {"operation", "load-history"}, {"task", "run/3"}, {"query", "no-such-native-soak-match"}, {"source", "previous"}} {
		calls = nil
		p.setPhase(&e, send, phase, time.Now())
		commands := []string{"diagnostics.filters.clear", "diagnostics.filter", "diagnostics.follow"}
		if phase == 1 {
			commands = append(commands, "diagnostics.select", "diagnostics.section")
		}
		if !slices.Equal(calls, commands) || filter[want.k] != want.v || follow.Enabled != (phase != 1) || len(p.issues) != 0 {
			t.Fatal(phase, calls, filter, follow, p.issues)
		}
	}
	for range 2 {
		p.command(func(string, json.RawMessage) string { return "failed" }, "diagnostics.open", nil)
	}
	if !slices.Equal(p.issues, []string{"diagnostics.open: failed"}) {
		t.Fatal(p.issues)
	}
	session := ProbeSession{current: p, checked: true}
	if session.Current() != p {
		t.Fatal("changed the run")
	}
	p.done = true
	if session.Current() != nil {
		t.Fatal("reopened a completed run")
	}
}
