package gitread

import (
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// SSHConfig contains connection metadata, never passwords or private keys.
// Authentication and aliases come from the user's existing OpenSSH configuration.
type SSHConfig struct {
	transport     *SSHTransport
	control       string
	Host          string `json:"host"`
	User          string `json:"user,omitempty"`
	Port          int    `json:"port,omitempty"`
	Git           string `json:"git,omitempty"`
	Python        string `json:"python,omitempty"`
	Adapter       string `json:"adapter,omitempty"` // empty preserves the legacy helper
	client        string // test seam; never accepted from settings or command JSON
	sftpSubsystem string // test seam for controlled subsystem rejection
}

func (s SSHConfig) EffectiveAdapter() string {
	if s.Adapter == "" {
		return "ssh-helper"
	}
	return s.Adapter
}
func (s SSHConfig) ID() string { return s.Location("/") }
func (s SSHConfig) Location(p string) string {
	if s.Host == "" {
		return p
	}
	host := s.Host
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if s.Port > 0 {
		host += ":" + strconv.Itoa(s.Port)
	}
	u := url.URL{Scheme: "ssh", Host: host, Path: p}
	if s.User != "" {
		u.User = url.User(s.User)
	}
	return u.String()
}
func (s SSHConfig) Validate() error {
	if s.Adapter != "" && s.Adapter != "ssh-helper" && s.Adapter != "ssh-native" {
		return errors.New("未知 SSH 执行策略")
	}
	if s.Host == "" || len(s.Host) > 255 || strings.HasPrefix(s.Host, "-") {
		return errors.New("SSH 主机格式无效")
	}
	for _, r := range s.Host {
		if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._-:", r) {
			return errors.New("SSH 主机格式无效")
		}
	}
	if s.Port < 0 || s.Port > 65535 || strings.ContainsAny(s.User, "\x00\r\n") || len(s.User) > 256 {
		return errors.New("SSH 用户或端口无效")
	}
	for i, value := range []string{s.Git, s.Python} {
		if i == 1 && s.Adapter == "ssh-native" {
			continue
		}
		defaultName := "git"
		if i == 1 {
			defaultName = "python3"
		}
		if len(value) > 4096 || strings.ContainsAny(value, "\x00\r\n") || value != "" && value != defaultName && !path.IsAbs(value) {
			return errors.New("远端程序须为默认名称或绝对路径")
		}
	}
	return nil
}
func ParseLocation(value string) (SSHConfig, string, error) {
	if !strings.HasPrefix(value, "ssh:") {
		return SSHConfig{}, value, nil
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "ssh" || u.Opaque != "" || u.RawQuery != "" || u.Fragment != "" {
		return SSHConfig{}, "", errors.New("SSH 仓库地址无效")
	}
	s := SSHConfig{Host: u.Hostname()}
	if u.User != nil {
		if _, password := u.User.Password(); password {
			return s, "", errors.New("SSH 地址不能包含密码")
		}
		s.User = u.User.Username()
	}
	if p := u.Port(); p != "" {
		s.Port, err = strconv.Atoi(p)
		if err != nil || s.Port == 0 {
			return s, "", errors.New("SSH 端口无效")
		}
	}
	if err = s.Validate(); err != nil {
		return s, "", err
	}
	if !path.IsAbs(u.Path) || strings.ContainsAny(u.Path, "\x00\r\n") {
		return s, "", errors.New("远程仓库须为绝对路径")
	}
	return s, path.Clean(u.Path), nil
}
func WithSSH(ctx context.Context, s SSHConfig) context.Context {
	e := ExecutorFromContext(ctx)
	e.SSH = s
	return WithExecutor(ctx, e)
}
func (r *Repo) Context(ctx context.Context) context.Context {
	return withEndpointBinding(ctx, r.Endpoint, r.binding)
}
func endpointConfiguration(s SSHConfig) SSHConfig { s.transport = nil; s.control = ""; return s }
func withEndpointBinding(ctx context.Context, endpoint SSHConfig, fallback *Binding) context.Context {
	// The task's captured profile wins over old metadata on a Repo descriptor.
	// Explicit WithSSH/ProbeSSH still creates a candidate binding when requested.
	if inherited := ExecutorFromContext(ctx).SSH; inherited.Host != "" && inherited.ID() == endpoint.ID() {
		return ctx
	}
	if fallback != nil && endpoint.Host != "" && endpointConfiguration(fallback.executor.SSH) == endpointConfiguration(endpoint) {
		return WithBinding(ctx, fallback)
	}
	return WithSSH(ctx, endpoint)
}
func (r *Repo) Identity() string {
	if r.Common == "" {
		return r.Location()
	}
	return r.Endpoint.Location(r.Common)
}
func (r *Repo) Location() string   { return r.Endpoint.Location(r.Path) }
func (r *Repo) At(p string) string { return r.Endpoint.Location(p) }
func Placeholder(location string) *Repo {
	s, p, err := ParseLocation(location)
	if err != nil {
		return &Repo{Path: location}
	}
	return &Repo{Path: p, Endpoint: s}
}

var ErrSSH = errors.New("SSH 连接或远端辅助程序失败")

//go:embed ssh_helper.py
var sshHelper string

type remoteRequest struct {
	Op       string   `json:"op"`
	Root     string   `json:"root"`
	Relative string   `json:"relative,omitempty"`
	Args     []string `json:"args,omitempty"`
	Git      string   `json:"git,omitempty"`
	Limit    int      `json:"limit,omitempty"`
	Timeout  float64  `json:"timeout,omitempty"`
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
func sshCommand(ctx context.Context, s SSHConfig, request remoteRequest) *readCommand {
	request.Timeout = 45
	if deadline, ok := ctx.Deadline(); ok {
		request.Timeout = max(.05, min(45, time.Until(deadline).Seconds()))
	}
	if s.Git == "" {
		request.Git = "git"
	} else {
		request.Git = s.Git
	}
	payload, _ := json.Marshal(request)
	python := s.Python
	if python == "" {
		python = "python3"
	}
	remote := shellQuote(python) + " -I -S -B -c " + shellQuote(sshHelper) + " " + shellQuote(base64.RawURLEncoding.EncodeToString(payload))
	cmd := sshRemoteCommand(ctx, s, remote)
	if cmd.Err == nil && !validRequestEncoding(request) {
		cmd.Err = &UnsupportedError{Capability: "path-encoding", Reason: "SSH helper 不支持非 UTF-8 路径或参数"}
	}
	return cmd
}
func sshRemoteCommand(ctx context.Context, s SSHConfig, remote string) *readCommand {
	return sshChannelCommand(ctx, s, remote, false)
}
func sshChannelCommand(ctx context.Context, s SSHConfig, remote string, subsystem bool) *readCommand {
	return sshChannelCommandOptions(ctx, s, remote, subsystem, false)
}
func sshChannelCommandOptions(ctx context.Context, s SSHConfig, remote string, subsystem, fresh bool) *readCommand {
	args := []string{"-T", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "UpdateHostKeys=no", "-o", "ConnectTimeout=8", "-o", "ServerAliveInterval=10", "-o", "ServerAliveCountMax=2", "-o", "ForwardAgent=no", "-o", "ClearAllForwardings=yes", "-o", "PermitLocalCommand=no", "-o", "RemoteCommand=none"}
	if fresh {
		args = append(args, "-o", "ControlMaster=no", "-o", "ControlPath=none", "-o", "LogLevel=ERROR")
	} else if s.control != "" {
		args = append(args, "-o", "Compression=yes", "-o", "ControlMaster=auto", "-o", "ControlPersist=30", "-o", "ControlPath="+s.control)
	}
	if s.User != "" {
		args = append(args, "-l", s.User)
	}
	if s.Port > 0 {
		args = append(args, "-p", strconv.Itoa(s.Port))
	}
	if subsystem {
		args = append(args, "-s")
	}
	args = append(args, "--", s.Host, remote)
	client := s.client
	if client == "" {
		client = "ssh"
	}
	if s.transport != nil {
		ctx = s.transport.commandContext(ctx)
	}
	cmd := exec.CommandContext(ctx, client, args...)
	cmd.WaitDelay = 250 * time.Millisecond
	if err := s.Validate(); err != nil {
		cmd.Err = err
	} else if s.transport != nil && s.transport.closed.Load() {
		cmd.Err = context.Canceled
	}
	return &readCommand{Cmd: cmd, sshContext: ctx}
}
func validRequestEncoding(request remoteRequest) bool {
	for _, value := range append([]string{request.Root, request.Relative, request.Git}, request.Args...) {
		if !utf8.ValidString(value) {
			return false
		}
	}
	return true
}
func commandFailure(ctx context.Context, operation string, err error, stderr string) error {
	if endpoint := ExecutorFromContext(ctx).SSH; endpoint.transport != nil && endpoint.transport.closed.Load() {
		return context.Canceled
	}
	if cfg := ExecutorFromContext(ctx).SSH; cfg.Host != "" {
		if cfg.Adapter == "ssh-native" && operation == "log" && isExitStatus(err, 124) {
			return context.DeadlineExceeded
		}
		if code, ok := exitStatus(err); ok && (code == 255 || code == 127 || strings.HasPrefix(stderr, "xggit-helper:") || strings.HasPrefix(stderr, "xggit-direct:")) {
			return fmt.Errorf("%w: %s: %w", ErrSSH, strings.TrimSpace(stderr), err)
		}
	}
	return gitFailure(operation, err, stderr)
}

// Kept for low-level protocol/unchanged-metadata acceptance tests. Production
// repository file reads use purpose-scoped boundRoot methods.
func (r *Repo) remoteFS(ctx context.Context, op, base, relative string, limit int) ([]byte, error) {
	return helperResource(r.Context(ctx), op, base, relative, limit, r.Location())
}
func helperResource(ctx context.Context, op, base, relative string, limit int, location ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cfg := ExecutorFromContext(ctx).SSH
	cmd := sshCommand(ctx, cfg, remoteRequest{Op: op, Root: base, Relative: relative, Limit: limit})
	traceLocation := cfg.Location(base)
	if len(location) > 0 && location[0] != "" {
		traceLocation = location[0]
	}
	result := executeBuffered(ctx, gitQuery{Dir: traceLocation, Operation: "remote-resource", Limit: max(4096, limit)}, cmd, remoteResourceFailure)
	return result.Output, result.Err
}
func remoteResourceFailure(ctx context.Context, operation string, err error, stderr string) error {
	if errors.Is(err, ErrUnsupported) {
		return err
	}
	if cfg := ExecutorFromContext(ctx).SSH; cfg.transport != nil && cfg.transport.closed.Load() {
		return context.Canceled
	}
	if code, ok := exitStatus(err); ok && strings.HasPrefix(stderr, "xggit-fs:") {
		switch code {
		case 72:
			return os.ErrNotExist
		case 73:
			return ErrLimit
		case 124:
			return context.DeadlineExceeded
		default:
			return errors.New(strings.TrimSpace(stderr))
		}
	}
	return fmt.Errorf("%w: %s: %w", ErrSSH, strings.TrimSpace(stderr), err)
}

// ProbeSSH checks the selected remote runtime and Git without opening a repo.
func ProbeSSH(ctx context.Context, cfg SSHConfig) (Capabilities, error) {
	if err := cfg.Validate(); err != nil {
		return Capabilities{}, err
	}
	inherited := ExecutorFromContext(ctx).SSH
	comparison := inherited
	comparison.control = ""
	comparison.transport = nil
	candidate := cfg
	candidate.control = ""
	candidate.transport = nil
	if comparison == candidate {
		cfg = inherited
	}
	info, err := probeGit(WithSSH(ctx, cfg), "")
	if err == nil && !strings.HasPrefix(info.GitVersion, "git version ") {
		err = fmt.Errorf("%w: 无法识别远端 Git", ErrSSH)
	}
	return info, err
}
