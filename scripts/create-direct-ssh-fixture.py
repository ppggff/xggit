#!/usr/bin/env python3
"""Explicitly create an owned temporary cancellation-test program, never a runtime helper."""
import argparse
import json
import pathlib
import subprocess

CONTROL = r'''#!/bin/bash
mode=
for arg do
 if [ "$mode" = inspect ]; then
  case "$arg" in ''|*[!0-9]*) exit 2;; esac
  if kill -0 "$arg" 2>/dev/null; then printf '%s:alive\n' "$arg"; else printf '%s:gone\n' "$arg"; fi
 elif [ "$arg" = inspect ]; then mode=inspect
 fi
done
[ "$mode" = inspect ] && exit 0
sleep 30 &
child=$!
printf '%s %s\n' "$$" "$child"
wait "$child"
'''


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--host', required=True, help='An existing authorized SSH alias')
    parser.add_argument('--output', type=pathlib.Path, required=True, help='New local JSON receipt')
    args = parser.parse_args()
    if args.output.exists():
        parser.error('output receipt already exists; choose a new filename')
    if args.host.startswith('-') or not args.host:
        parser.error('invalid SSH alias')
    script = "set -eu\numask 077\nroot=$(mktemp -d /tmp/xggit-direct-qa.XXXXXXXX)\ncat > \"$root/control-git\" <<'XGGIT_CONTROL_EOF'\n" + CONTROL + "XGGIT_CONTROL_EOF\nchmod 700 \"$root/control-git\"\nprintf '%s\\n' \"$root\"\n"
    result = subprocess.run(['ssh', '-T', '-o', 'BatchMode=yes', '-o', 'StrictHostKeyChecking=yes', '-o', 'UpdateHostKeys=no', '-o', 'ConnectTimeout=8', '--', args.host, '/bin/sh -s'], input=script, text=True, capture_output=True, check=True, timeout=20)
    root = result.stdout.strip()
    if not root.startswith('/tmp/xggit-direct-qa.') or any(c in root for c in '\r\n\x00'):
        raise RuntimeError('unexpected fixture response: ' + repr(result.stdout))
    receipt = {'host': args.host, 'root': root, 'program': root + '/control-git'}
    with args.output.open('x') as stream:
        json.dump(receipt, stream, indent=2)
        stream.write('\n')
    args.output.chmod(0o600)
    print(json.dumps(receipt))


if __name__ == '__main__':
    main()
