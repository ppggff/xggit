package automation

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Match the same issue across calls without keeping a second copy of the text.
type feedbackKey struct{ kind, command, intent, problem string }

type Feedback struct {
	Kind     string `json:"kind"`
	CallID   string `json:"callId,omitempty"`
	Command  string `json:"command,omitempty"`
	Intent   string `json:"intent,omitempty"`
	Problem  string `json:"problem"`
	Expected string `json:"expected,omitempty"`
	Outcome  string `json:"outcome,omitempty"`
}
type feedbackMessage struct {
	Epoch    string   `json:"epoch"`
	Feedback Feedback `json:"feedback"`
}

func NewCallID() string         { return "c_" + randomToken(8) }
func validCallID(s string) bool { return strings.HasPrefix(s, "c_") && validHex(s[2:], 16) }

// A guard against accidental pastes, not a classifier for arbitrary prose.
var pastedContent = regexp.MustCompile("(?i)(://|@|[/\\\\]|[{}`]|--[a-z]|xggit:|xggitctl\\s+\\S+\\s+\\S+|[0-9a-f]{16,}|[[:alnum:]_-]{36,}|bearer\\s|(?:token|secret|password|api[_-]?key)\\s*[:=]|-----BEGIN|\\w+\\.(?:go|js|ts|json|md|py|txt|swift|rs|cpp|java|csv|yaml|yml)\\b)")

func (f Feedback) Validate() *Error {
	bad := func(message string) *Error { return &Error{Code: "invalid_arguments", Message: message} }
	if !slices.Contains([]string{"missing", "confusing", "unexpected", "inefficient", "unclear"}, f.Kind) {
		return bad("use feedback --help to choose a feedback type")
	}
	if f.Command != "" && UsageCommand(f.Command) == "unknown" {
		return bad("use a known command name without options, or omit --command")
	}
	if f.CallID != "" && !validCallID(f.CallID) {
		return bad("invalid --call ID")
	}
	if !slices.Contains([]string{"", "completed", "workaround", "blocked"}, f.Outcome) {
		return bad("use completed, workaround or blocked")
	}
	if strings.TrimSpace(f.Problem) == "" {
		return bad("--problem is required")
	}
	for _, text := range []string{f.Intent, f.Problem, f.Expected} {
		if !utf8.ValidString(text) || utf8.RuneCountInString(text) > 240 || strings.IndexFunc(text, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 || pastedContent.MatchString(text) {
			return bad("use one short plain sentence per field (max 240 characters), without paths, code, commands or secrets")
		}
	}
	return nil
}

func (s *Server) FeedbackState() (bool, int) {
	if s == nil {
		return false, 0
	}
	l := &s.usage
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.feedbackEpoch != "", len(l.feedback)
}

func (s *Server) recordFeedback(raw json.RawMessage) Response {
	var msg feedbackMessage
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if dec.Decode(&msg) != nil || dec.Decode(new(any)) != io.EOF {
		return failure("invalid_arguments")
	}
	f := msg.Feedback
	if err := f.Validate(); err != nil {
		return Response{Error: err}
	}
	l := &s.usage
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.feedbackEpoch == "" || msg.Epoch != l.feedbackEpoch {
		return failure("feedback_disabled")
	}
	if f.CallID != "" {
		i := slices.IndexFunc(l.entries, func(v UsageEvent) bool { return v.CallID == f.CallID })
		if i < 0 {
			return failure("call_unavailable")
		}
		if f.Command != "" && f.Command != l.entries[i].Command {
			return failure("call_mismatch")
		}
	}
	key := feedbackKey{f.Kind, f.Command, f.Intent, f.Problem}
	if _, ok := l.feedbackSeen[key]; ok {
		return Response{Ready: true, Data: json.RawMessage(`{"status":"duplicate","localOnly":true}`)}
	}
	if l.feedbackSeen == nil {
		l.feedbackSeen = make(map[feedbackKey]struct{})
	}
	l.feedbackSeen[key] = struct{}{}
	l.feedback = append(l.feedback, f)
	l.revision++
	return Response{Ready: true, Data: json.RawMessage(`{"status":"saved","localOnly":true}`)}
}

// Pin the submit to the discovery snapshot. Never retry a lost acknowledgement.
func SendFeedback(ctx context.Context, dir, instance string, f Feedback) (Response, error) {
	if err := f.Validate(); err != nil {
		return Response{}, err
	}
	d, err := ReadDiscoveryFile(DiscoveryPath(dir))
	if err != nil {
		return Response{}, &Error{Code: "app_unavailable", Message: "xggit is unavailable"}
	}
	if d.Instance != instance || d.Version != CLIProtocol {
		return Response{}, &Error{Code: "connection_changed", Message: "check the current instance"}
	}
	if !validHex(d.FeedbackEpoch, 32) {
		return Response{}, &Error{Code: "feedback_disabled", Message: "local feedback is off"}
	}
	b, _ := json.Marshal(feedbackMessage{d.FeedbackEpoch, f})
	return call(ctx, d, Request{Method: "cli.feedback", Local: true, Protocol: d.Version, Instance: d.Instance, Run: d.Run, Arguments: b})
}
