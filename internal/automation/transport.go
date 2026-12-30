// Package automation serves fixed projections and an allowlisted local CLI.
// Both protocols use a private discovery file and an authenticated loopback endpoint.
package automation

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const MaxResponse = 1 << 20

type Request struct {
	Local      bool            `json:"local,omitempty"`
	Protocol   int             `json:"protocol,omitempty"`
	Instance   string          `json:"instance,omitempty"`
	Author     string          `json:"author,omitempty"`
	AuthorHash string          `json:"authorHash,omitempty"`
	Name       string          `json:"name,omitempty"`
	Command    string          `json:"command,omitempty"`
	Grant      string          `json:"grant,omitempty"`
	Arguments  json.RawMessage `json:"arguments,omitempty"`
	Repository string          `json:"repository,omitempty"`
	Page       string          `json:"page,omitempty"`
	Kind       string          `json:"kind,omitempty"`
	Revision   string          `json:"revision,omitempty"`
	StartLine  int             `json:"startLine,omitempty"`
	LineCount  int             `json:"lineCount,omitempty"`
	Method     string          `json:"method"`
	Run        string          `json:"run,omitempty"`
	RequestID  string          `json:"requestId,omitempty"`
	Query      string          `json:"query,omitempty"`
	After      string          `json:"after,omitempty"`
	WaitMillis int             `json:"waitMillis,omitempty"`
}
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

type Response struct {
	Data  json.RawMessage `json:"data,omitempty"`
	Error *Error          `json:"error,omitempty"`
	Key   string          `json:"key,omitempty"`
	Ready bool            `json:"ready"`
}
type Query func(context.Context, Request) Response
type Discovery struct {
	FeedbackEpoch string `json:"feedbackEpoch,omitempty"`
	UsageEpoch    string `json:"usageEpoch,omitempty"`
	Version       int    `json:"version"`
	Instance      string `json:"instance"`
	Run           string `json:"run,omitempty"`
	URL           string `json:"url"`
	Token         string `json:"token"`
}
type Server struct {
	usage    usageLog
	listener uint64
	info     Discovery
	file     string
	http     *http.Server
	cancel   context.CancelFunc
	once     sync.Once
}

func DiscoveryPath(stateDir string) string {
	return filepath.Join(stateDir, "automation", "endpoint.json")
}
func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}
func failure(code string) Response { return Response{Error: &Error{code, code}} }

func Validate(r Request) error {
	if strings.HasPrefix(r.Method, "cli.") {
		return validateCLI(r)
	}
	if r.Protocol != 0 || r.Instance != "" || r.Author != "" || r.AuthorHash != "" || r.Name != "" {
		return errors.New("invalid_arguments")
	}
	if r.Method == "collaboration" {
		if r.Command == "" || len(r.Command) > 80 || len(r.Grant) != 64 || len(r.Arguments) == 0 || len(r.Arguments) > 65536 || r.Run == "" || len(r.Run) > 80 || r.Repository != "" || r.Page != "" || r.Kind != "" || r.Revision != "" || r.StartLine != 0 || r.LineCount != 0 || r.RequestID != "" || r.Query != "" || r.After != "" || r.WaitMillis != 0 {
			return errors.New("invalid_arguments")
		}
		return nil
	}
	if r.Command != "" || r.Grant != "" || len(r.Arguments) > 0 {
		return errors.New("invalid_arguments")
	}

	if r.Method != "context" && (r.Repository != "" || r.Page != "" || r.Kind != "" || r.Revision != "" || r.StartLine != 0 || r.LineCount != 0) {
		return errors.New("invalid_arguments")
	}
	if len(r.Query) > 256 || len(r.Run) > 80 || len(r.RequestID) > 80 || len(r.After) > 64 || r.WaitMillis < 0 || r.WaitMillis > 15000 {
		return errors.New("invalid_arguments")
	}
	switch r.Method {
	case "state", "commands":
		if r.Run != "" || r.RequestID != "" || r.After != "" || r.WaitMillis != 0 || r.Method == "state" && r.Query != "" {
			return errors.New("invalid_arguments")
		}
	case "context":
		if r.Run == "" || r.Repository == "" || len(r.Repository) > 2048 || r.Page == "" || len(r.Page) > 80 || len(r.Revision) > 80 || r.RequestID != "" || r.Query != "" || r.After != "" || r.WaitMillis != 0 || r.StartLine < 0 || r.StartLine > 1000000000 || r.LineCount < 0 || r.LineCount > 200 {
			return errors.New("invalid_arguments")
		}
		switch r.Kind {
		case "summary":
			if r.Revision != "" || r.StartLine != 0 || r.LineCount != 0 {
				return errors.New("invalid_arguments")
			}
		case "commit", "file", "diff-old", "diff-new":
			if r.Revision == "" {
				return errors.New("invalid_arguments")
			}
		default:
			return errors.New("invalid_arguments")
		}
	case "result", "wait":
		if r.Run == "" || r.RequestID == "" || r.Query != "" || r.Method == "result" && (r.After != "" || r.WaitMillis != 0) {
			return errors.New("invalid_arguments")
		}
	default:
		return errors.New("read_only")
	}
	return nil
}

// Start is called only after the application preference is explicitly enabled.
// Each start uses a new port and credential. The discovery file is private,
// atomic, and is removed only by the instance which owns it.
func Start(stateDir string, query Query) (*Server, error) {
	return start(stateDir, Discovery{Version: 1, Instance: randomToken(16)}, query)
}

func start(stateDir string, identity Discovery, query Query) (*Server, error) {
	file := DiscoveryPath(stateDir)
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("invalid automation directory")
	}
	if runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return nil, errors.New("automation directory must be private")
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	identity.URL, identity.Token = "http://"+ln.Addr().String()+"/query", randomToken(32)
	s := &Server{info: identity, file: file, cancel: cancel, listener: nextListener.Add(1)}
	busy := make(chan struct{}, 8)
	s.http = &http.Server{ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 15 * time.Second, MaxHeaderBytes: 8192, BaseContext: func(net.Listener) context.Context { return ctx }}
	s.http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/query" {
			http.Error(w, "not found", 404)
			return
		}
		if r.Host != ln.Addr().String() || r.Header.Get("Origin") != "" {
			http.Error(w, "forbidden", 403)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+s.info.Token)) != 1 {
			http.Error(w, "unauthorized", 401)
			return
		}
		select {
		case busy <- struct{}{}:
			defer func() { <-busy }()
		default:
			http.Error(w, "busy", 429)
			return
		}
		limit := int64(131072)
		if identity.Version == CLIProtocol {
			limit = MaxCLITodoArguments + 8192
		}
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
		decoder.DisallowUnknownFields()
		var req Request
		if decoder.Decode(&req) != nil || decoder.Decode(new(any)) != io.EOF || Validate(req) != nil ||
			(identity.Version == CLIProtocol) != strings.HasPrefix(req.Method, "cli.") {
			http.Error(w, "invalid read-only query", 400)
			return
		}
		requestCtx, done := context.WithTimeout(r.Context(), 18*time.Second)
		defer done()
		var response Response
		switch {
		case identity.Version == CLIProtocol && req.Protocol != CLIProtocol:
			response = failure("version_mismatch")
		case identity.Version == CLIProtocol && req.Instance != identity.Instance:
			response = failure("instance_mismatch")
		case identity.Version == CLIProtocol && req.Run != identity.Run:
			response = failure("stale_run")
		case req.Local && req.Method == "cli.feedback":
			response = s.recordFeedback(req.Arguments)
		case req.Local && req.Method == "cli.usage":
			response = s.recordUsage(req.Arguments)
		default:
			response = query(requestCtx, req)
		}
		if req.Method == "wait" || req.Method == "cli.todo.show" && req.WaitMillis > 0 {
			wait := time.Duration(req.WaitMillis) * time.Millisecond
			if wait == 0 {
				wait = 5 * time.Second
			}
			deadline := time.NewTimer(wait)
			defer deadline.Stop()
			tick := time.NewTicker(150 * time.Millisecond)
			defer tick.Stop()
			for response.Error == nil && !response.Ready && (req.After == "" || response.Key == req.After) {
				select {
				case <-requestCtx.Done():
					return
				case <-deadline.C:
					goto send
				case <-tick.C:
					response = query(requestCtx, req)
				}
			}
		}
	send:
		b, err := json.Marshal(response)
		if err != nil || len(b) > MaxResponse {
			http.Error(w, "response too large", 413)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Xggit-Instance", s.info.Instance)
		w.Header().Set("X-Xggit-Run", s.info.Run)
		_, _ = w.Write(b)
	})
	if err := publishDiscovery(file, s.info); err != nil {
		cancel()
		ln.Close()
		return nil, err
	}
	go func() { _ = s.http.Serve(ln) }()
	return s, nil
}
func publishDiscovery(file string, info Discovery) error {
	tmp, err := os.CreateTemp(filepath.Dir(file), ".endpoint-")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	err = json.NewEncoder(tmp).Encode(info)
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(name, file)
	}
	return err
}
func (s *Server) Close() {
	if s != nil {
		s.once.Do(func() {
			s.usage.mu.Lock()
			s.usage.stop()
			s.usage.closed = true
			s.usage.mu.Unlock()
			s.cancel()
			_ = s.http.Close()
			if d, e := ReadDiscoveryFile(s.file); e == nil && d.Token == s.info.Token {
				_ = os.Remove(s.file)
			}
		})
	}
}
func ClearDiscovery(stateDir string) {
	file := DiscoveryPath(stateDir)
	if _, err := ReadDiscoveryFile(file); err == nil {
		_ = os.Remove(file)
	}
}
func ReadDiscoveryFile(file string) (Discovery, error) {
	var d Discovery
	st, err := os.Lstat(file)
	if err != nil {
		return d, err
	}
	if !st.Mode().IsRegular() || st.Size() > 4096 || runtime.GOOS != "windows" && st.Mode().Perm()&0077 != 0 {
		return d, errors.New("invalid private discovery file")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return d, err
	}
	if err = json.Unmarshal(b, &d); err != nil {
		return d, err
	}
	u, err := url.Parse(d.URL)
	if err != nil || u.Scheme != "http" || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Path != "/query" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || !validHex(d.Token, 64) {
		return d, errors.New("invalid local discovery")
	}
	if d.Version == 1 && !validHex(d.Instance, 32) || d.Version == CLIProtocol && (!ValidInstance(d.Instance) || d.Run == "" || len(d.Run) > 80) {
		return d, errors.New("invalid local discovery identity")
	}
	return d, nil
}
func Call(ctx context.Context, stateDir string, req Request) (Response, error) {
	if err := Validate(req); err != nil {
		return Response{}, err
	}
	d, err := ReadDiscoveryFile(DiscoveryPath(stateDir))
	if err != nil || d.Version != 1 {
		return Response{}, errors.New("xggit read-only access is not available; enable it in the running application")
	}
	return call(ctx, d, req)
}

func call(ctx context.Context, d Discovery, req Request) (Response, error) {
	b, _ := json.Marshal(req)
	r, err := http.NewRequestWithContext(ctx, "POST", d.URL, strings.NewReader(string(b)))
	if err != nil {
		return Response{}, err
	}
	r.Header.Set("Authorization", "Bearer "+d.Token)
	r.Header.Set("Content-Type", "application/json")
	// Each call owns a fresh transport and closes it after the body is read.
	// Let the local client finish reading before closing the loopback socket.
	// Sending Connection: close here could lose a completed operation's reply.
	transport := &http.Transport{Proxy: nil}
	if req.Local {
		// Retry connection setup only. Once any request bytes could have been
		// sent, a navigation or publication must never be transparently replayed.
		transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
			dialer := net.Dialer{Timeout: time.Second}
			conn, e := dialer.DialContext(ctx, network, addr)
			if e == nil || ctx.Err() != nil {
				return conn, e
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(35 * time.Millisecond):
			}
			return dialer.DialContext(ctx, network, addr)
		}
	}
	defer transport.CloseIdleConnections()
	client := http.Client{Transport: transport, Timeout: 19 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(r)
	if err != nil {
		if req.Local {
			var op *net.OpError
			if errors.As(err, &op) && op.Op == "dial" {
				return Response{}, &Error{Code: "app_unavailable", Message: "unable to reach local xggit: " + op.Err.Error()}
			}
			if ctx.Err() != nil {
				return Response{}, ctx.Err()
			}
			return Response{}, &Error{Code: "connection_interrupted", Message: "response lost; check state or receipt before retrying"}
		}
		return Response{}, &Error{Code: "app_unavailable", Message: "xggit is stopped or its local connection is disabled"}
	}
	defer res.Body.Close()
	if req.Local && res.StatusCode == http.StatusTooManyRequests {
		return Response{}, &Error{Code: "server_busy", Message: "xggit is busy; reduce parallel requests"}
	}
	if res.StatusCode != 200 || res.Header.Get("X-Xggit-Instance") != d.Instance || d.Version == CLIProtocol && res.Header.Get("X-Xggit-Run") != d.Run {
		return Response{}, errors.New("xggit query refused or instance changed")
	}
	b, err = io.ReadAll(io.LimitReader(res.Body, MaxResponse+1))
	if err != nil || len(b) > MaxResponse {
		return Response{}, errors.New("invalid xggit response")
	}
	var response Response
	if err = json.Unmarshal(b, &response); err != nil {
		return response, err
	}
	if response.Error != nil {
		return response, response.Error
	}
	return response, nil
}
