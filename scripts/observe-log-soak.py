#!/usr/bin/env python3
"""Maintain generated evidence for one finite, isolated log-soak process.

Does not send notifications, schedule future work, change application settings,
or write human-maintained development documents.
"""
import argparse
from datetime import datetime, timezone
import hashlib
import json
from pathlib import Path
import re
import statistics
import tempfile
import time


def timestamp(value):
    return datetime.fromisoformat(value.replace('Z', '+00:00'))


def duration_seconds(value):
    parts = re.findall(r'([0-9]+(?:\.[0-9]+)?)(ms|h|m|s)', value)
    if not parts or ''.join(n + u for n, u in parts) != value:
        raise ValueError('invalid duration')
    return sum(float(n) * {'h': 3600, 'm': 60, 's': 1, 'ms': .001}[u] for n, u in parts)


def evaluate(raw):
    requested = duration_seconds(raw['Duration'])
    samples = raw['Samples']
    start = timestamp(raw['Started'])
    times = [timestamp(s['At']) for s in samples]
    elapsed = (times[-1] - start).total_seconds() if times else 0
    warm = [s for s in samples if (timestamp(s['At']) - start).total_seconds() >= min(300, requested / 2)]
    gaps = [(b - a).total_seconds() for a, b in zip([start] + times, times)]
    issues = []
    if raw.get('Failure'): issues.append(raw['Failure'])
    cfg = raw['Config']
    limit = cfg['FileMiB'] * cfg['Files'] * (1 << 20)
    if any(s['Files'] > cfg['Files'] or s['DiskBytes'] > limit for s in samples): issues.append('retention limit exceeded')
    if any(s['Dropped'] for s in samples): issues.append('dropped write messages')
    if raw['State'] == 'complete':
        if elapsed + .01 < requested: issues.append('requested wall time not reached')
        if not samples or samples[-1]['Events'] < requested * 9: issues.append('less than 90 percent of nominal event coverage')
        if max(gaps, default=0) > 90: issues.append('sampling gap exceeds 90 seconds; sleep or workload interruption requires review')
        if any(g < 0 for g in gaps) or any(g == 0 for g in gaps[1:]): issues.append('sampling timestamps are not strictly increasing from the start')
        if not warm or not all(s['RSSBytes'] > 0 for s in warm): issues.append('RSS evidence unavailable')
    state = raw['State']
    if state == 'complete' and issues: state = 'incomplete'
    metrics = {}
    for key in ('HeapLive', 'HeapSys', 'RSSBytes', 'DiskBytes'):
        values = [s[key] for s in warm]
        metrics[key] = {'min': min(values), 'median': statistics.median(values), 'max': max(values)} if values else None
    return {'state': state, 'validated': state == 'complete', 'updatedUTC': datetime.now(timezone.utc).isoformat(), 'requestedSeconds': requested, 'observedSeconds': elapsed, 'events': samples[-1]['Events'] if samples else 0, 'sampleCount': len(samples), 'maxSampleGapSeconds': max(gaps, default=0), 'issues': issues, 'warmMetrics': metrics, 'scope': 'isolated generated Store workload; not a two-hour native GUI soak or a proof of absence of leaks', 'raw': raw}


def atomic_text(path, text):
    path.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile(mode='w', dir=path.parent, prefix='.soak-', delete=False) as f:
        f.write(text)
        temp = Path(f.name)
    temp.replace(path)


def publish(out, result):
    atomic_text(out / 'soak-status.json', json.dumps(result, ensure_ascii=False, indent=2) + '\n')
    labels = {'running': '运行中', 'complete': '已完成所请求时长及有界负载检查', 'failed': '失败', 'incomplete': '证据不完整，需要复核', 'canceled': '已取消'}
    lines = ['# 独立日志长时测试状态', '', labels.get(result['state'], result['state']), '', f"更新：{result['updatedUTC']}", '', f"请求 {result['requestedSeconds'] / 60:.1f} 分钟，已观测 {result['observedSeconds'] / 60:.1f} 分钟；{result['events']} 个生成事件，{result['sampleCount']} 次采样。", '', '运行中不代表通过；完成状态只验证实际时长、事件覆盖、采样连续性、轮转上限、无丢弃及RSS采样可用，不宣称没有内存泄漏。', '', '| 预热后观测 | 最小 MiB | 中位 MiB | 最大 MiB |', '| --- | ---: | ---: | ---: |']
    for key, m in result['warmMetrics'].items():
        if m:
            lines.append(f"| {key} | {m['min'] / (1 << 20):.2f} | {m['median'] / (1 << 20):.2f} | {m['max'] / (1 << 20):.2f} |")
    if result['issues']:
        lines += ['', '需要复核：' + '; '.join(result['issues'])]
    lines += ['', '范围：独立 Store 生成负载。不是原生界面连续运行两小时的证明。数据和限制见 [JSON](soak-status.json)。', '']
    atomic_text(out / 'soak-status.md', '\n'.join(lines))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument('--receipt', required=True, type=Path)
    p.add_argument('--out', required=True, type=Path)
    p.add_argument('--once', action='store_true')
    p.add_argument('--binary', type=Path)
    args = p.parse_args()
    binary_hash = hashlib.sha256(args.binary.read_bytes()).hexdigest() if args.binary else None
    while True:
        raw = json.loads(args.receipt.read_text())
        if not Path(raw['Root']).name.startswith('xggit-log-soak-'):
            raise ValueError('requires isolated soak receipt')
        result = evaluate(raw)
        result['binarySHA256'] = binary_hash
        result['sourceBoundary'] = 'runner built at start of this phase, before the optional archive cancellation checks; final UI/cache/export paths verified separately'
        publish(args.out, result)
        if args.once or raw['State'] != 'running':
            print(json.dumps({k: result[k] for k in ('state', 'validated', 'observedSeconds', 'events', 'issues')}))
            return 0 if args.once or result['validated'] else 1
        # Finite guard: never leave an observer running after an unreported kill.
        if (datetime.now(timezone.utc) - timestamp(raw['Started'])).total_seconds() > duration_seconds(raw['Duration']) + 600:
            result['state'], result['validated'] = 'incomplete', False
            result['issues'].append('runner did not publish completion within ten minutes of its deadline')
            publish(args.out, result)
            return 1
        time.sleep(30)


if __name__ == '__main__':
    raise SystemExit(main())
