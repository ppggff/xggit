#!/usr/bin/env python3
"""Read native QA receipts; never controls an application or user settings."""
import argparse
import json
from pathlib import Path
import statistics
import time


def evaluate(receipt, result, samples):
    duration = receipt['plan']['DurationSeconds']
    issues = list(result.get('Issues') or [])
    if not result.get('Complete') or not result.get('Validated'):
        issues.append('native producer/UI report is not validated and complete')
    if result.get('ID') != receipt['plan']['ID']:
        issues.append('native run identity differs from receipt')
    if result.get('ElapsedSeconds', 0) < duration:
        issues.append('native elapsed duration is incomplete')
    if result.get('Ticks', 0) < duration * .9:
        issues.append('native UI tick coverage below 90 percent')
    if result.get('Draws', 0) < result.get('Ticks', 0):
        issues.append('native draw coverage below UI ticks')
    if any(result.get(key, 91) > 90 for key in ('MaxTickGapSeconds', 'MaxDrawGapSeconds')):
        issues.append('native UI tick/draw gap exceeds 90 seconds')
    if duration >= 120 and result.get('ReferenceChecks', 0) == 0:
        issues.append('no native filter reference checks')
    if len(samples) < max(2, duration // 60):
        issues.append('too few UI/RSS samples')
    if any(not s.get('rssBytes') for s in samples):
        issues.append('current native RSS unavailable')
    if any(s.get('pid') != result.get('PID') for s in samples):
        issues.append('sample PID changed during the uninterrupted GUI run')
    if any(s.get('issues') for s in samples):
        issues.append('native sample contains recorded failures')
    if any(s.get('storage', {}).get('Dropped', 0) or s.get('storage', {}).get('Failure') for s in samples):
        issues.append('native sample reports storage drops or failure')
    expected_policy = {'Level': 'debug', 'Save': True, 'CaptureGit': True,
                       'FileMiB': 8, 'Files': 8, 'Days': 7, 'OutputKiB': 1024}
    if any(s.get('policy') != expected_policy or not s.get('storage', {}).get('Saving') for s in samples):
        issues.append('native capture/retention policy differs from plan')
    if any(s.get('generated', 0) > 50 and s.get('publishedCurrentMaxID', 0) < s['generated'] * .9 for s in samples):
        issues.append('generated workload did not enter published diagnostics')
    gaps = [b['elapsedSeconds'] - a['elapsedSeconds'] for a, b in zip(samples, samples[1:])]
    if gaps and max(gaps) > 90:
        issues.append('native sampling gap exceeds 90 seconds')
    if any(gap < 0 for gap in gaps):
        issues.append('native elapsed time reset during the run')
    if samples and (samples[0]['elapsedSeconds'] > 90 or duration - samples[-1]['elapsedSeconds'] > 90):
        issues.append('native samples do not cover the beginning and end')
    if samples and samples[-1].get('generated', 0) < duration * 9:
        issues.append('synthetic workload coverage below 90 percent')
    warm = [s for s in samples if s['elapsedSeconds'] >= min(600, duration / 4)]
    rss = [s['rssBytes'] / (1 << 20) for s in warm]
    n = max(1, len(rss) // 4)
    return {'state': 'complete' if not issues else 'failed', 'validated': not issues,
            'issues': issues, 'durationSeconds': result.get('ElapsedSeconds'),
            'samples': len(samples), 'maxSampleGapSeconds': max(gaps, default=0),
            'generated': samples[-1].get('generated') if samples else None,
            'warmRSSMiB': {'min': min(rss, default=0), 'max': max(rss, default=0),
                           'firstQuarterMedian': statistics.median(rss[:n]) if rss else 0,
                           'lastQuarterMedian': statistics.median(rss[-n:]) if rss else 0},
            'scope': 'instrumented native QA window; synthetic logs, UI commands and draw callbacks; reference/sampling overhead included; not OS input latency or proof of no leaks'}


def observe(receipt_path, out, once=False):
    receipt = json.loads(receipt_path.read_text())
    root = Path(receipt['root'])
    if not root.name.startswith('xggit-logfollow-') or Path(receipt['state']).parent != root:
        raise ValueError('isolated GUI receipt required')
    out.mkdir(parents=True, exist_ok=True)
    deadline = time.monotonic() + receipt['plan']['DurationSeconds'] + 300
    while True:
        try:
            result = json.loads((root / 'native-soak-result.json').read_text())
        except FileNotFoundError:
            result = None
        try:
            lines = (root / 'native-soak-samples.jsonl').read_text().splitlines(keepends=True)
            samples = [json.loads(line) for line in lines if line.endswith('\n') and line.strip()]
        except FileNotFoundError:
            samples = []
        if result:
            status = evaluate(receipt, result, samples)
            (out / 'native-result.json').write_text(json.dumps(result, indent=2))
            (out / 'native-samples.json').write_text(json.dumps(samples, indent=2))
        else:
            try:
                native = json.loads((root / 'native-soak-status.json').read_text())
            except FileNotFoundError:
                native = {}
            status = {'state': 'running', 'validated': False, 'samples': len(samples),
                      'native': native, 'scope': 'incomplete native GUI soak'}
        if not result and time.monotonic() > deadline:
            status = {'state': 'timed-out', 'validated': False, 'issues': ['native report did not complete before observer deadline']}
        tmp = out / 'status.tmp'
        tmp.write_text(json.dumps(status, indent=2))
        tmp.replace(out / 'status.json')
        if once or status['state'] != 'running':
            print(json.dumps(status))
            return 0 if status.get('validated') else (0 if once else 1)
        time.sleep(30)


if __name__ == '__main__':
    parser = argparse.ArgumentParser()
    parser.add_argument('--receipt', type=Path, required=True)
    parser.add_argument('--out', type=Path, required=True)
    parser.add_argument('--once', action='store_true')
    args = parser.parse_args()
    raise SystemExit(observe(args.receipt, args.out, args.once))
