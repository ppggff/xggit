import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location('observer', Path(__file__).with_name('observe-log-soak.py'))
observer = importlib.util.module_from_spec(spec)
spec.loader.exec_module(observer)


def fixture(state='complete', elapsed=7200, events=72000, gap=False):
    from datetime import datetime, timedelta, timezone
    start = datetime(2026, 11, 2, tzinfo=timezone.utc)
    times = list(range(0, elapsed + 1, 60))
    if gap: times = [x for x in times if not 600 <= x <= 1200]
    return {'Duration': '2h0m0s', 'Started': start.isoformat(), 'State': state, 'Config': {'FileMiB': 8, 'Files': 8}, 'Samples': [{'At': (start + timedelta(seconds=i)).isoformat(), 'Events': events if i == times[-1] else i * 10, 'Files': 8, 'DiskBytes': 64 << 20, 'HeapLive': 50 << 20, 'HeapSys': 175 << 20, 'RSSBytes': 150 << 20, 'Dropped': 0} for i in times]}


class ObserverTest(unittest.TestCase):
    def test_running_never_claims_pass(self):
        self.assertFalse(observer.evaluate(fixture('running', 3600, 36000))['validated'])

    def test_completed_wall_time_without_coverage_is_incomplete(self):
        self.assertEqual(observer.evaluate(fixture(events=1000))['state'], 'incomplete')
        self.assertEqual(observer.evaluate(fixture(gap=True))['state'], 'incomplete')
        self.assertEqual(observer.evaluate(fixture(elapsed=3600, events=36000))['state'], 'incomplete')

    def test_completed_continuous_bounded_workload(self):
        self.assertTrue(observer.evaluate(fixture())['validated'])
        raw = fixture(); raw['Samples'][-1]['Dropped'] = 1
        self.assertFalse(observer.evaluate(raw)['validated'])

    def test_missing_initial_samples_cannot_claim_continuity(self):
        for skipped in (60, 120):
            raw = fixture()
            raw['Samples'] = raw['Samples'][skipped:]
            self.assertEqual(observer.evaluate(raw)['state'], 'incomplete')

    def test_nonmonotonic_samples_cannot_claim_continuity(self):
        for replacement in (0, 1):
            raw = fixture()
            raw['Samples'][2]['At'] = raw['Samples'][replacement]['At']
            self.assertFalse(observer.evaluate(raw)['validated'])


if __name__ == '__main__':
    unittest.main()
