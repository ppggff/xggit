//go:build xggit_log_soak

package app

// This file is compiled only into the isolated native acceptance executable.
// It drives stable application commands on the UI thread, rather than exposing
// a production control socket or editing persisted UI state to simulate input.
import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"xggit/internal/buildinfo"
	"xggit/internal/diagnostic"
	"xggit/internal/viewui"
)

type logSoakPlan struct {
	ID              string
	DurationSeconds int
	PhaseSeconds    int
}
type logSoakMessage struct {
	name   string
	data   []byte
	append bool
	ack    chan error
}
type nativeLogSoak struct {
	plan                                          logSoakPlan
	root                                          string
	started, tick, sample, lastDraw, phaseStarted time.Time
	phase, samples, draws, ticks                  int
	maxDrawGap, maxTickGap                        time.Duration
	issues                                        []string
	writer                                        chan logSoakMessage
	writeFailure                                  chan string
	done                                          bool
	sampleDue                                     bool
	referenceChecks                               int
}

var logSoakProbe *nativeLogSoak
var logSoakChecked bool

func loadNativeLogSoak() *nativeLogSoak {
	if logSoakChecked {
		return logSoakProbe
	}
	logSoakChecked = true
	state := os.Getenv("XGGIT_STATE_DIR")
	if runtime.GOOS != "darwin" || buildinfo.Identifier != "dev.xggit.qa.versionfiles" || state == "" || !strings.HasPrefix(filepath.Base(filepath.Dir(state)), "xggit-logfollow-") {
		return nil
	}
	root := filepath.Dir(state)
	data, err := os.ReadFile(filepath.Join(root, "soak-plan.json"))
	var plan logSoakPlan
	if err != nil || json.Unmarshal(data, &plan) != nil || plan.ID == "" || plan.DurationSeconds < 10 || plan.DurationSeconds > 86400 || plan.PhaseSeconds < 2 {
		return nil
	}
	var prior struct {
		ID       string
		Complete bool
	}
	if data, err := os.ReadFile(filepath.Join(root, "native-soak-result.json")); err == nil && json.Unmarshal(data, &prior) == nil && prior.ID == plan.ID && prior.Complete {
		return nil
	}
	p := &nativeLogSoak{plan: plan, root: root, phase: -1, writer: make(chan logSoakMessage, 128), writeFailure: make(chan string, 1)}
	go p.writeLoop()
	logSoakProbe = p
	return p
}

func (p *nativeLogSoak) writeLoop() {
	var failure error
	for msg := range p.writer {
		path := filepath.Join(p.root, msg.name)
		var err error
		if msg.append {
			var f *os.File
			f, err = os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
			if err == nil {
				_, err = f.Write(append(msg.data, '\n'))
				if closeErr := f.Close(); err == nil {
					err = closeErr
				}
			}
		} else {
			tmp := path + ".tmp"
			err = os.WriteFile(tmp, msg.data, 0600)
			if err == nil {
				err = os.Rename(tmp, path)
			}
		}
		if err != nil {
			failure = err
			select {
			case p.writeFailure <- err.Error():
			default:
			}
		}
		if msg.ack != nil {
			msg.ack <- failure
		}
	}
}

func (p *nativeLogSoak) publish(name string, value any, appendLine bool) {
	data, err := json.Marshal(value)
	if err != nil {
		p.issue("encode report: " + err.Error())
		return
	}
	select {
	case p.writer <- logSoakMessage{name: name, data: data, append: appendLine}:
	default:
		p.issue("sampling writer queue overflow")
	}
}

// Wait off the UI thread until every queued sample and the stop request has
// reached disk. A late writer failure must never produce a successful receipt.
func (p *nativeLogSoak) finish(status map[string]any) {
	issues := append([]string(nil), p.issues...)
	go func() {
		ack := make(chan error, 1)
		data, _ := json.Marshal(map[string]any{"ID": "", "Count": 0})
		p.writer <- logSoakMessage{name: "control.json", data: data, ack: ack}
		if err := <-ack; err != nil {
			issues = append(issues, "report write: "+err.Error())
		}
		status["Issues"], status["Validated"] = issues, len(issues) == 0
		data, err := json.Marshal(status)
		if err == nil {
			path := filepath.Join(p.root, "native-soak-result.json")
			if err = os.WriteFile(path+".tmp", data, 0600); err == nil {
				err = os.Rename(path+".tmp", path)
			}
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "Native log soak report:", err)
		}
		close(p.writer)
	}()
}
func (p *nativeLogSoak) issue(s string) {
	for _, old := range p.issues {
		if old == s {
			return
		}
	}
	p.issues = append(p.issues, s)
}

func (p *nativeLogSoak) command(a *App, id string, args map[string]any) {
	if args == nil {
		args = map[string]any{}
	}
	data, _ := json.Marshal(args)
	result := a.ExecuteUICommand(UICommandRequest{Version: UICommandSchema, ID: id, Arguments: data, Source: "native-log-soak"})
	if result.Status != "completed" && result.Status != "accepted" {
		p.issue(id + ": " + result.Status)
	}
}

func (p *nativeLogSoak) setPhase(a *App, phase int, now time.Time) {
	p.phase, p.phaseStarted = phase, now
	if a.diagnostic.detailOpen {
		p.command(a, "diagnostics.detail.close", nil)
	}
	p.command(a, "diagnostics.filters.clear", nil)
	args := map[string]any{"source": "all", "query": "", "operation": "", "task": ""}
	switch phase % 6 {
	case 1:
		args["query"] = "log"
	case 2:
		args["operation"] = "load-history"
	case 3:
		for i := len(a.diagnostic.entries) - 1; i >= 0; i-- {
			e := a.diagnostic.entries[i]
			if e.Kind == "app" && e.Operation == "load-history" {
				args["task"] = diagnosticKey(e)
				break
			}
		}
	case 4:
		args["query"] = "no-such-native-soak-match"
	case 5:
		args["source"] = "previous"
	}
	p.command(a, "diagnostics.filter", args)
	p.command(a, "diagnostics.follow", map[string]any{"enabled": phase%6 != 1})
	if phase%6 == 1 {
		for i := len(a.diagnostic.entries) - 1; i >= 0; i-- {
			e := a.diagnostic.entries[i]
			if e.Detail != nil {
				p.command(a, "diagnostics.select", map[string]any{"target": diagnosticKey(e)})
				p.command(a, "diagnostics.section", map[string]any{"section": "stdout"})
				break
			}
		}
	}
}

func (a *App) observeLogSoak(c *ui.Context) {
	if a.win == nil {
		// NewWindow can render before assigning its returned handle to App.
		c.After(time.Millisecond)
		return
	}
	p := loadNativeLogSoak()
	if p == nil || p.done {
		return
	}
	c.After(time.Second)
	draw := viewui.DrawProbe(c)
	p.lastDraw, p.maxDrawGap, p.draws = draw.Last, draw.MaxGap, draw.Count
	now := time.Now()
	if p.started.IsZero() {
		if !a.diagnostic.open {
			p.command(a, "diagnostics.open", nil)
			return
		}
		if a.diagnostic.job.busy {
			return
		}
		p.started, p.tick, p.sample = now, now, now.Add(-time.Minute)
		p.publish("control.json", map[string]any{"ID": p.plan.ID, "Count": min(p.plan.DurationSeconds*10+100, 864000), "Mode": "soak"}, false)
		p.publish("native-soak-events.jsonl", map[string]any{"event": "started", "time": now, "pid": os.Getpid(), "build": buildinfo.Build, "identity": buildinfo.Identifier}, true)
	}
	tickDue := now.Sub(p.tick) >= time.Second
	if !tickDue && !p.sampleDue {
		return
	}
	if tickDue {
		p.maxTickGap = max(p.maxTickGap, now.Sub(p.tick))
		p.tick = now
		p.ticks++
	}
	select {
	case failure := <-p.writeFailure:
		p.issue("report write: " + failure)
	default:
	}
	phase := int(now.Sub(p.started).Seconds()) / p.plan.PhaseSeconds
	if phase != p.phase && !a.diagnostic.job.busy {
		p.setPhase(a, phase, now)
		c.After(0)
	}
	complete := now.Sub(p.started) >= time.Duration(p.plan.DurationSeconds)*time.Second
	if now.Sub(p.sample) >= time.Minute || complete {
		p.sampleDue = true
	}
	if p.sampleDue && (a.diagnostic.job.busy || a.diagnostic.liveJob.busy) {
		c.After(100 * time.Millisecond)
		return
	}
	if p.sampleDue {
		p.sampleDue = false
		p.sample = now
		p.samples++
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)
		rss := uint64(0)
		if data, err := exec.Command("/bin/ps", "-p", strconv.Itoa(os.Getpid()), "-o", "rss=").Output(); err == nil {
			rss, _ = strconv.ParseUint(strings.TrimSpace(string(data)), 10, 64)
			rss *= 1024
		}
		v := a.diagnosticUIState()
		policy := diagnostic.Default.Config()
		if policy.Level != "debug" || !policy.Save || !policy.CaptureGit || policy.FileMiB != 8 || policy.Files != 8 || policy.Days != 7 || policy.OutputKiB != 1024 || !v.Storage.Saving {
			p.issue("native workload capture/retention policy differs from plan")
		}
		if v.Storage.Dropped != 0 {
			p.issue("diagnostic disk queue dropped records")
		}
		if v.Error != "" || v.Storage.Failure != "" {
			p.issue("diagnostic storage/view failure: " + v.Error + "/" + v.Storage.Failure)
		}
		if v.Visible > diagnostic.ArchiveCapacity {
			p.issue("visible record cap exceeded")
		}
		// A full reference predicate is checked at sampling points, not every
		// draw. Its allocations are part of this QA workload, not normal UI.
		if !v.Loading && now.Sub(p.phaseStarted) > 2*time.Second {
			p.referenceChecks++
			merged := diagnostic.MergeEntries(a.diagnostic.archived, a.diagnostic.liveCache.memory, diagnostic.Default.Run())
			if !reflect.DeepEqual(merged, a.diagnostic.entries) {
				p.issue("published merge differs from full reference")
			}
			want := filterDiagnosticEntries(merged, currentDiagnosticFilterKey(&a.diagnostic), diagnostic.ArchiveCapacity, false)
			if !reflect.DeepEqual(want, a.filteredDiagnostics()) {
				p.issue("published filter differs from full reference")
			}
		}
		var generated struct {
			ID        string
			Generated int
		}
		data, _ := os.ReadFile(filepath.Join(p.root, "progress.json"))
		json.Unmarshal(data, &generated)
		var observedMax, currentMax uint64
		for _, e := range a.diagnostic.entries {
			if e.Run == diagnostic.Default.Run() {
				observedMax = max(observedMax, e.ID)
			}
		}
		for _, e := range diagnostic.Default.Snapshot() {
			currentMax = max(currentMax, e.ID)
		}
		if currentMax > observedMax+50 {
			p.issue("GUI published snapshot lags memory by more than 50 records")
		}
		if generated.Generated > 50 && observedMax < uint64(generated.Generated*9/10) {
			p.issue("synthetic workload did not enter published diagnostic records")
		}
		if complete && (generated.ID != p.plan.ID || generated.Generated < int(float64(p.plan.DurationSeconds)*9)) {
			p.issue("synthetic producer coverage below 90 percent")
		}
		sample := map[string]any{"time": now, "elapsedSeconds": now.Sub(p.started).Seconds(), "phase": p.phase, "pid": os.Getpid(), "rssBytes": rss, "heapAlloc": mem.HeapAlloc, "heapInuse": mem.HeapInuse, "heapObjects": mem.HeapObjects, "totalAlloc": mem.TotalAlloc, "numGC": mem.NumGC, "draws": p.draws, "ticks": p.ticks, "maxDrawGapSeconds": p.maxDrawGap.Seconds(), "maxTickGapSeconds": p.maxTickGap.Seconds(), "retained": v.Retained, "visible": v.Visible, "source": v.Source, "operation": v.Operation, "task": v.Task, "query": v.Query, "follow": v.Follow, "following": v.Following, "detail": v.Detail, "generated": generated.Generated, "loading": v.Loading, "storage": v.Storage, "issues": p.issues}
		sample["policy"], sample["publishedCurrentMaxID"] = policy, observedMax
		p.publish("native-soak-samples.jsonl", sample, true)
	}
	status := map[string]any{"ID": p.plan.ID, "Complete": complete, "PID": os.Getpid(), "Build": buildinfo.Build, "Started": p.started, "ElapsedSeconds": now.Sub(p.started).Seconds(), "DurationSeconds": p.plan.DurationSeconds, "Samples": p.samples, "Draws": p.draws, "Ticks": p.ticks, "MaxDrawGapSeconds": p.maxDrawGap.Seconds(), "MaxTickGapSeconds": p.maxTickGap.Seconds(), "Issues": p.issues, "Scope": "isolated instrumented native GUI; synthetic diagnostics; sampling/reference overhead included; no OS input-latency or no-leak claim"}
	p.publish("native-soak-status.json", status, false)
	if complete {
		if p.plan.DurationSeconds >= 120 && p.referenceChecks == 0 {
			p.issue("no independent filter reference checks completed")
		}
		if p.ticks < int(float64(p.plan.DurationSeconds)*.9) {
			p.issue("UI frame-tick coverage below 90 percent")
		}
		if p.maxTickGap > 90*time.Second {
			p.issue("UI tick gap exceeded 90 seconds")
		}
		if p.lastDraw.IsZero() || now.Sub(p.lastDraw) > 90*time.Second || p.maxDrawGap > 90*time.Second {
			p.issue("native draw gap exceeded 90 seconds")
		}
		if p.draws < p.ticks {
			p.issue("native draw callbacks did not keep up with sampled UI ticks")
		}
		status["Issues"] = p.issues
		status["Validated"] = len(p.issues) == 0
		status["Finished"] = now
		status["ReferenceChecks"] = p.referenceChecks
		p.done = true
		p.finish(status)
		fmt.Printf("Native log soak completed: samples=%d issues=%d\n", p.samples, len(p.issues))
	}
}
