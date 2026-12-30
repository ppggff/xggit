package automation

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

const UsageLimit = 200

// Only vocabulary from this file can enter the report. No raw argv, addresses,
// identifiers, output, error messages or client-provided timestamps.
type UsageEvent struct {
	CallID     string `json:"callId,omitempty"`
	Command    string `json:"command"`
	Result     string `json:"result"`
	DurationMS int64  `json:"durationMs"`
	All        bool   `json:"all,omitempty"`
	Cursor     bool   `json:"cursor,omitempty"`
	JSON       bool   `json:"json,omitempty"`
	Guarded    bool   `json:"guarded,omitempty"`
	Comparison string `json:"comparison,omitempty"`
	Resource   string `json:"resource,omitempty"`
	Issue      string `json:"issue,omitempty"`
}

func UsageCommand(name string) string {
	switch name {
	case "read", "open", "inspect", "resolve", "mark", "compare", "workspace", "history", "status", "back", "forward",
		"repo list", "repo resolve", "repo alias", "repo switch", "page list", "page switch", "page top", "page refresh",
		"history latest", "history next", "history prev", "history head", "history select", "history list",
		"commit show", "commit files", "commit open", "branch list", "tag list", "worktree list", "file list", "file next", "file prev", "file select", "file read", "file open", "file blame", "blame read",
		"diff read", "diff files", "ui state", "ui show", "ui open", "ui result", "ui mark", "ui find", "ui filter", "ui background", "workspace list", "git read",
		"todo list", "todo show", "todo open", "todo create", "todo reply", "todo update", "receipt get", "author list":
		return name
	}
	return "unknown"
}

func (v UsageEvent) sanitized() UsageEvent {
	if !validCallID(v.CallID) {
		v.CallID = ""
	}
	v.Command = UsageCommand(v.Command)
	switch v.Result {
	case "ok", "repository_unavailable", "different_worktree", "no_active_repo", "operation_unavailable", "selection_changed", "projection_too_large", "invalid_arguments", "context_removed", "connection_interrupted", "app_unavailable", "instance_mismatch", "version_mismatch", "stale_run", "connection_changed", "permission_denied", "content_read_disabled", "not_found", "invalid_target", "revision_conflict", "request_key_conflict", "parent_mismatch", "cursor_expired", "source_unavailable", "source_changed", "source_ref_expired", "parent_required", "path_unavailable", "lines_unavailable", "view_changed", "target_changed", "revision_conflict_ui", "worktree_unavailable", "object_unavailable", "unknown_mention", "wait_timeout", "server_busy", "page_limit", "invalid_response", "execution_failed", "capability_unavailable", "line_too_large", "source_too_large", "binary_or_non_utf8", "offset_out_of_range", "target_unavailable", "invalid_side", "access_disabled":
	default:
		v.Result = "other_error"
	}
	switch v.Resource {
	case "app/info", "app/repositories", "git/blob", "git/blobs", "git/diff", "git/workspace", "git/commit", "git/commits", "git/tree", "git/blame", "ui/current", "ui/tabs", "ui/history", "collab/todos", "collab/todo", "collab/thread":
	default:
		v.Resource = ""
	}
	switch v.Issue {
	case "unknown_command", "unsupported_option", "missing_value", "duplicate_option", "all_conflict":
	default:
		v.Issue = ""
	}
	switch v.Comparison {
	case "HEAD INDEX", "HEAD WORKTREE", "INDEX WORKTREE", "revisions":
	default:
		v.Comparison = ""
	}
	v.DurationMS = max(0, min(3600000, v.DurationMS))
	return v
}

type usageMessage struct {
	Epoch string     `json:"epoch"`
	Event UsageEvent `json:"event"`
}

// ReportUsage only targets the endpoint and recording period seen before
// the invocation. A missing acknowledgement cannot change the CLI outcome.
func ReportUsage(ctx context.Context, d Discovery, v UsageEvent) {
	if d.Version != CLIProtocol || !validHex(d.UsageEpoch, 32) {
		return
	}
	b, _ := json.Marshal(usageMessage{d.UsageEpoch, v.sanitized()})
	ctx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	_, _ = call(ctx, d, Request{Method: "cli.usage", Local: true, Protocol: d.Version, Instance: d.Instance, Run: d.Run, Arguments: b})
}

// The two collections have independent lifetimes. A new epoch discards only
// the data owned by the previous one. Neither epoch is part of a user report.
type reportPeriods struct {
	epoch         string
	feedbackEpoch string
}

type usageLog struct {
	reportPeriods
	feedback     []Feedback
	feedbackSeen map[feedbackKey]struct{}
	mu           sync.Mutex
	closed       bool
	unpublished  bool
	entries      []UsageEvent
	total        int
	revision     uint64
}

// ReportVersion identifies one observed report in this process. Reopening a
// listener starts another identity even if both retained counts are the same.
// No discovery credential or server handle leaves the service.
type ReportVersion struct {
	Listener, Revision uint64
}

var nextListener atomic.Uint64
var ErrReportChanged = errors.New("CLI report changed")

// ReportState captures both permissions, the retained counts and their shared
// version in one read. A full buffer may change version without changing size.
type ReportState struct {
	Version         ReportVersion
	Usage, Feedback bool
	Calls, Notes    int
}

func (s *Server) reportStateLocked(state *ReportState) {
	l := &s.usage
	state.Version = ReportVersion{Listener: s.listener, Revision: l.revision}
	state.Usage, state.Feedback = l.epoch != "", l.feedbackEpoch != ""
	state.Calls, state.Notes = len(l.entries), len(l.feedback)
}

func (s *Server) ReportState() (state ReportState) {
	if s != nil {
		s.usage.mu.Lock()
		s.reportStateLocked(&state)
		s.usage.mu.Unlock()
	}
	return state
}

func (l *usageLog) stop() { l.install(reportPeriods{}) }

// Called under mu. Replacing both periods never walks the discarded feedback.
func (l *usageLog) install(next reportPeriods) {
	if next.feedbackEpoch != l.feedbackEpoch {
		l.feedback = nil
		l.feedbackSeen = nil
	}
	if l.epoch != "" && next.epoch != l.epoch {
		l.entries = nil
		l.total = 0
		for i := range l.feedback {
			l.feedback[i].CallID = ""
		}
	}
	l.reportPeriods = next
	l.revision++
}

func (s *Server) SetUsageRecording(enabled bool) error {
	l := &s.usage
	l.mu.Lock()
	err := s.configureReports(enabled, l.feedbackEpoch != "", false)
	l.mu.Unlock()
	return err
}

// ConfigureReports can revoke collection even if publication fails. Clearing
// retained records under unchanged consent requires a versioned ClearReport.
func (s *Server) ConfigureReports(usage, feedback bool) error {
	s.usage.mu.Lock()
	err := s.configureReports(usage, feedback, false)
	s.usage.mu.Unlock()
	return err
}

// ClearReport checks the observation and rotates both periods under the same
// lock that accepts incoming calls and feedback. Consent is never supplied by
// a stale button or command.
func (s *Server) ClearReport(expected ReportVersion, usage, feedback bool) error {
	if s == nil {
		return ErrReportChanged
	}
	s.usage.mu.Lock()
	defer s.usage.mu.Unlock()
	var state ReportState
	s.reportStateLocked(&state)
	if state.Version != expected {
		return ErrReportChanged
	}
	return s.configureReports(usage, feedback, true)
}

func (s *Server) configureReports(usage, feedback, clear bool) error {
	l := &s.usage
	if l.closed || s.info.Version != CLIProtocol {
		return errors.New("CLI connection unavailable")
	}
	same := usage == (l.epoch != "") && feedback == (l.feedbackEpoch != "")
	if clear && !same {
		return errors.New("CLI report settings changed")
	}
	if !clear && same && !l.unpublished {
		return nil
	}
	return l.configure(usage, feedback, clear, s.publishPeriods)
}

// Configure and incoming reports share the lock through publication. A failed
// clear leaves the original records, deduplication set and revision intact.
func (l *usageLog) configure(usage, feedback, clear bool, publish func(reportPeriods) error) error {
	retained := l.reportPeriods
	if !usage {
		retained.epoch = ""
	}
	if !feedback {
		retained.feedbackEpoch = ""
	}
	next := retained
	if usage && (clear || next.epoch == "") {
		next.epoch = randomToken(16)
	}
	if feedback && (clear || next.feedbackEpoch == "") {
		next.feedbackEpoch = randomToken(16)
	}
	if err := publish(next); err != nil {
		if retained != l.reportPeriods {
			l.install(retained)
			l.unpublished = true // Retry publication even if consent is unchanged.
		}
		return err
	}
	if next != l.reportPeriods {
		l.install(next)
	}
	l.unpublished = false
	return nil
}

func (s *Server) publishPeriods(next reportPeriods) error {
	d := s.info
	d.UsageEpoch, d.FeedbackEpoch = next.epoch, next.feedbackEpoch
	current, err := ReadDiscoveryFile(s.file)
	if err != nil || current.Token != d.Token {
		return errors.New("CLI connection changed")
	}
	return publishDiscovery(s.file, d)
}

func (s *Server) recordUsage(raw json.RawMessage) Response {
	var msg usageMessage
	if json.Unmarshal(raw, &msg) != nil {
		return failure("invalid_arguments")
	}
	l := &s.usage
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.epoch == "" || msg.Epoch != l.epoch {
		return failure("recording_disabled")
	}
	if len(l.entries) == UsageLimit {
		copy(l.entries, l.entries[1:])
		l.entries = l.entries[:UsageLimit-1]
	}
	l.entries = append(l.entries, msg.Event.sanitized())
	l.total++
	l.revision++
	return Response{Ready: true}
}

type UsageReport struct {
	Feedback        []Feedback     `json:"feedback,omitempty"`
	TextIsUntrusted bool           `json:"textIsUntrusted,omitempty"`
	SchemaVersion   int            `json:"schemaVersion"`
	Protocol        int            `json:"protocol"`
	Dropped         int            `json:"dropped"`
	Failures        int            `json:"failures"`
	Commands        map[string]int `json:"commands"`
	Errors          map[string]int `json:"errors,omitempty"`
	Entries         []UsageEvent   `json:"entries"`
}

func (s *Server) UsageReport() UsageReport {
	_, out, _ := s.readReport(nil)
	return out
}

// ReportPreview returns the counts, version and text source for one frame.
func (s *Server) ReportPreview() (ReportState, UsageReport) {
	state, out, _ := s.readReport(nil)
	return state, out
}

func (s *Server) UsageReportAt(expected ReportVersion) (UsageReport, error) {
	_, out, err := s.readReport(&expected)
	return out, err
}

func (s *Server) readReport(expected *ReportVersion) (ReportState, UsageReport, error) {
	var state ReportState
	var out UsageReport
	if s != nil {
		l := &s.usage
		l.mu.Lock()
		s.reportStateLocked(&state)
		if expected != nil && (state.Version != *expected || l.closed) {
			l.mu.Unlock()
			return ReportState{}, UsageReport{}, ErrReportChanged
		}
		out.Entries = slices.Clone(l.entries)
		out.Dropped = l.total - len(l.entries)
		out.Feedback = slices.Clone(l.feedback)
		out.TextIsUntrusted = len(l.feedback) > 0
		l.mu.Unlock()
	} else if expected != nil {
		return ReportState{}, UsageReport{}, ErrReportChanged
	}
	out.SchemaVersion, out.Protocol = 1, CLIProtocol
	out.Commands, out.Errors = map[string]int{}, map[string]int{}
	for _, v := range out.Entries {
		out.Commands[v.Command]++
		if v.Result != "ok" {
			out.Errors[v.Result]++
			out.Failures++
		}
	}
	return state, out, nil
}
