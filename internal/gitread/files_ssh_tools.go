package gitread

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
)

const basicFilesScript = `set -f
export LC_ALL=C
fail() { printf 'xggit-fs:%s\n' "$2" >&2; exit "$1"; }
op=$1 root=$2 remaining=$3 limit=$4 metadata=$5
cd -P -- "$root" 2>/dev/null || { [ -d "$root" ] && fail 77 'root permission denied'; fail 72 'root unavailable'; }
current=$PWD
while [[ "$remaining" == */* ]]; do
 part=${remaining%%/*}
 remaining=${remaining#*/}
 current=$current/$part
 [ ! -L "$current" ] || fail 74 'directory symlink rejected'
 [ -d "$current" ] || fail 72 'directory unavailable'
 [ -x "$current" ] || fail 77 'directory permission denied'
done
file=$current/$remaining
if [ "$op" = submodule ]; then
 [ ! -L "$file" ] && [ -d "$file" ] || fail 74 'submodule is not a directory'
 [ -e "$file/.git" ] || [ -L "$file/.git" ] || fail 72 'submodule not initialized'
 printf '%s' "$root/$3"
 exit
fi
if [ -L "$file" ]; then
 [ "$metadata" = 0 ] || fail 74 'metadata is not a regular file'
 # The sentinel keeps command substitution from stripping target newlines.
 value=$(readlink -n "$file" && printf '.') || fail 75 'readlink -n unavailable'
 value=${value%.}
 if [ "$op" = size ]; then printf '%s' "${#value}"; exit; fi
 [ "${#value}" -le "$limit" ] || fail 73 'content limit'
 printf '%s' "$value"
 exit
fi
[ -e "$file" ] || fail 72 'file unavailable'
[ -f "$file" ] || fail 74 'not a regular file'
[ -r "$file" ] || fail 77 'file permission denied'
size=$(stat -f '%z' "$file" 2>/dev/null) || size=
case "$size" in ''|*[!0-9]*) size=$(stat -c '%s' -- "$file" 2>/dev/null) || fail 75 'supported stat unavailable';; esac
case "$size" in ''|*[!0-9]*) fail 75 'invalid stat result';; esac
if [ "$op" = size ]; then printf '%s' "$size"; exit; fi
[ "$size" -le "$limit" ] || fail 73 'content limit'
head -c "$((limit+1))" "$file" || fail 74 'file read failed'
`

func (f *nativeFiles) toolsQuery(ctx context.Context, root repositoryRoot, op, name string, limit int) ([]byte, error) {
	metadata := "0"
	if root.purpose == commonRoot {
		metadata = "1"
	}
	args := []string{"/bin/bash", "--noprofile", "--norc", "-c", basicFilesScript, "xggit-files", op, root.path, name, strconv.Itoa(limit), metadata}
	cmd := sshDirectScriptCommand(ctx, f.cfg, directGitScript, args)
	result := executeBuffered(ctx, gitQuery{Dir: root.location, Operation: "ssh-tools-" + op, Limit: limit}, cmd, toolsFileFailure)
	return result.Output, result.Err
}
func toolsFileFailure(ctx context.Context, op string, err error, stderr string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if cfg := ExecutorFromContext(ctx).SSH; cfg.transport != nil && cfg.transport.closed.Load() {
		return context.Canceled
	}
	message := ""
	for _, line := range strings.Split(stderr, "\n") {
		if strings.HasPrefix(line, "xggit-fs:") {
			message = line
		}
	}
	if code, ok := exitStatus(err); ok && message != "" {
		switch code {
		case 72:
			return os.ErrNotExist
		case 73:
			return ErrLimit
		case 77:
			return os.ErrPermission
		case 124:
			return context.DeadlineExceeded
		case 75:
			return &UnsupportedError{Capability: CapRestrictedFiles, Reason: message}
		}
		return errors.New(message)
	}
	return commandFailure(ctx, op, err, stderr)
}
