package gitread

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Internal prototype: not accepted from saved profiles until restricted files
// have their own no-helper implementation and acceptance.
func newDirectSSHBinding(executor Executor) (*Binding, error) {
	if executor.SSH.Host == "" {
		return nil, fmt.Errorf("direct SSH requires a remote endpoint")
	}
	if err := executor.SSH.Validate(); err != nil {
		return nil, err
	}
	b := NewBinding(executor)
	b.runner = processGitRunner{executor: executor, direct: true}
	b.info.Backend = "ssh-direct-prototype"
	b.files = directUnavailableFiles{}
	return b, nil
}
func directUnsupported(id CapabilityID) error {
	return &UnsupportedError{Capability: id, Reason: "直接 SSH 原型尚未提供此读取能力"}
}

type directUnavailableFiles struct{}

func (directUnavailableFiles) Read(context.Context, repositoryRoot, string, int) ([]byte, error) {
	return nil, directUnsupported(CapRestrictedFiles)
}
func (directUnavailableFiles) Size(context.Context, repositoryRoot, string) (int64, error) {
	return 0, directUnsupported(CapRestrictedFiles)
}
func (directUnavailableFiles) SubmodulePath(context.Context, repositoryRoot, string) (string, error) {
	return "", directUnsupported(CapSubmodule)
}

// Bash job control gives each background job its own group without setsid(1).
// Git reads a finite input file (or /dev/null). Channel EOF remains an independent
// cancellation signal, including while a silent Git is not reading its stdin.
// FD 4 carries command stderr and explicit protocol errors. Keep Bash job
// control diagnostics on the supervisor's own stderr, including during fork.
const directProcessInput = `exec 4>&2 2>/dev/null
set -m || { printf 'xggit-direct: job control unavailable\n' >&4; exit 125; }
umask 077
gitpid= watcher= timer= inputpid= tmp=
cleanup() {
 trap - EXIT
 trap '' HUP TERM
 # A signal may arrive between an asynchronous launch and assigning $!.
 # Also enumerate this shell's live jobs, including stopped jobs, so cleanup
 # cannot miss the newly launched group. Retain recorded groups: even after
 # a leader exits, descendants may still belong to its group.
 for p in "$gitpid" "$watcher" "$timer" "$inputpid" $(jobs -pr) $(jobs -ps); do
  if [ -n "$p" ]; then kill -KILL -- "-$p" 2>/dev/null || :; fi
 done
 wait 2>/dev/null || :
 if [ -n "$tmp" ]; then /bin/rm -rf -- "$tmp"; fi
}
trap cleanup EXIT
trap 'exit 124' HUP TERM
budget=$1
shift
( trap - EXIT HUP TERM; sleep "$budget"; kill -TERM "$$" ) </dev/null >&2 &
timer=$!
exec 3<&0
IFS= read -r size <&3 || exit 124
case "$size" in ''|*[!0-9]*) printf 'xggit-direct: invalid input length\n' >&4; exit 125;; esac
if [ "${#size}" -gt 8 ] || [ "$size" -gt 33554432 ]; then printf 'xggit-direct: input limit\n' >&4; exit 125; fi
input=/dev/null
if [ "$size" -gt 0 ]; then
 tmp=$(mktemp -d /tmp/xggit-direct-input.XXXXXXXX) || { printf 'xggit-direct: temporary input unavailable\n' >&4; exit 125; }
 input=$tmp/input
 head -c "$size" <&3 > "$input" &
 inputpid=$!
 wait "$inputpid" 2>/dev/null || exit 124
 inputpid=
 actual=$(wc -c < "$input")
 [ "$actual" -eq "$size" ] || exit 124
fi
( trap - EXIT HUP TERM; IFS= read -r canceled <&3; kill -TERM "$$" ) 3<&3 </dev/null >&2 &
watcher=$!
`
const directProcessWait = `
wait "$gitpid" 2>/dev/null
status=$?
exit "$status"
`
const directGitScript = directProcessInput + `exec -- "$@" 2>&4 4>&- 3<&- < "$input" &
gitpid=$!
` + directProcessWait

func sshDirectCommand(ctx context.Context, cfg SSHConfig, args []string) *readCommand {
	program := cfg.Git
	if program == "" {
		program = "git"
	}
	return sshDirectScriptCommand(ctx, cfg, directGitScript, append([]string{program}, args...))
}

// Only fixed, application-owned scripts reach this adapter. All variable data
// are separate quoted arguments; this is not a general remote shell API.
func sshDirectScriptCommand(ctx context.Context, cfg SSHConfig, script string, args []string) *readCommand {
	budget := 45.0
	if deadline, ok := ctx.Deadline(); ok {
		budget = max(.05, min(45, time.Until(deadline).Seconds()))
	}
	// The remote login shell only expands its PATH; all request argv remain quoted
	// data. env -i removes GIT_*, BASH_ENV, exported functions and shell options.
	remote := "/usr/bin/env -i PATH=\"$PATH\" HOME=\"$HOME\" XDG_CONFIG_HOME=\"${XDG_CONFIG_HOME:-}\" LC_ALL=C GIT_OPTIONAL_LOCKS=0 GIT_NO_LAZY_FETCH=1 GIT_TERMINAL_PROMPT=0 GIT_CONFIG_NOSYSTEM=1 GIT_CONFIG_GLOBAL=/dev/null GIT_ATTR_NOSYSTEM=1 GIT_PAGER=cat /bin/bash --noprofile --norc -c " + shellQuote(script) + " xggit-direct " + shellQuote(strconv.FormatFloat(budget, 'f', 3, 64))
	for _, arg := range args {
		remote += " " + shellQuote(arg)
	}
	cmd := sshRemoteCommand(ctx, cfg, remote)
	cmd.lengthInput = true
	for _, arg := range args {
		if strings.ContainsRune(arg, 0) {
			cmd.Err = fmt.Errorf("Git argument contains NUL")
			break
		}
	}
	return cmd
}
