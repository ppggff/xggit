#!/usr/bin/env python3
"""Create owned synthetic archives/state for the guarded native QA executable."""
import argparse
import datetime as dt
import json
import os
from pathlib import Path
import tempfile


def prepare(out, duration, phase, count):
    if out.exists():
        raise ValueError('receipt already exists')
    root = Path(tempfile.mkdtemp(prefix='xggit-logfollow-gui-'))
    state = root / 'state'
    logs = state / 'logs'
    logs.mkdir(parents=True, mode=0o700)
    (state / 'workspace').mkdir(mode=0o700)
    settings = {'Diagnostics': {'Level': 'debug', 'Save': True, 'CaptureGit': True,
                               'FileMiB': 8, 'Files': 8, 'Days': 7, 'OutputKiB': 1024},
                'Theme': 'accent-dark', 'Language': 'zh-Hans', 'Font': 'monospace',
                'FontSize': 13, 'TabSize': 4, 'HoverModifier': 'shift',
                'Sidebar': 235, 'History': 290, 'Files': 270, 'OpenSessions': []}
    (state / 'settings.json').write_text(json.dumps(settings))
    (state / 'workspace/window.json').write_text(json.dumps({'main': {'x': 100, 'y': 90, 'width': 1100, 'height': 760}}))
    started = dt.datetime.now(dt.timezone.utc) - dt.timedelta(minutes=2)
    names = [f'read-{i}.jsonl' for i in range(7, 0, -1)] + ['read-current.jsonl']
    files, f, size, written = [], None, 0, 0
    try:
        for i in range(count):
            parent = i - i % 8 + 1
            record = {'ID': i + 1, 'Run': ('1' if i < count // 2 else '2') * 24,
                      'Started': (started + dt.timedelta(microseconds=i)).isoformat().replace('+00:00', 'Z'),
                      'Duration': 1000000, 'Repository': 'repo-1', 'Kind': 'app' if i % 8 == 0 else 'git',
                      'Operation': 'load-history' if i % 8 == 0 else 'log', 'Result': 'ok', 'ExitCode': 0}
            if i % 8:
                record['Parent'] = parent
            if i == 1001:
                record['Operation'] = 'blame'
            data = (json.dumps(record, separators=(',', ':')) + '\n').encode()
            if f is None or size + len(data) > 8 << 20:
                if f:
                    f.close()
                if len(files) == len(names):
                    f = None
                    break
                path = logs / names[len(files)]
                f = path.open('xb')
                files.append(path)
                size = 0
            f.write(data)
            size += len(data)
            written += 1
    finally:
        if f:
            f.close()
    plan = {'ID': root.name, 'DurationSeconds': duration, 'PhaseSeconds': phase}
    (root / 'soak-plan.json').write_text(json.dumps(plan))
    (root / 'control.json').write_text(json.dumps({'ID': '', 'Count': 0}))
    for path in state.rglob('*'):
        if path.is_file():
            path.chmod(0o600)
    receipt = {'root': str(root), 'state': str(state), 'plan': plan, 'seedEntries': written,
               'seedBytes': sum(p.stat().st_size for p in files), 'pid': None,
               'scope': 'synthetic native GUI QA; no user repositories or daily state'}
    out.parent.mkdir(parents=True, exist_ok=True)
    with out.open('x') as f:
        json.dump(receipt, f, indent=2)
    print(json.dumps(receipt))


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--receipt', required=True, type=Path)
    parser.add_argument('--duration', type=int, default=7200)
    parser.add_argument('--phase', type=int, default=120)
    parser.add_argument('--entries', type=int, default=300000)
    args = parser.parse_args()
    if not 10 <= args.duration <= 86400 or args.phase < 2 or not 0 <= args.entries <= 400000:
        parser.error('invalid bounded QA workload')
    prepare(args.receipt, args.duration, args.phase, args.entries)
