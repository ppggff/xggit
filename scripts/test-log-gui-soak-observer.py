#!/usr/bin/env python3
import copy
import importlib.util
from pathlib import Path
import unittest

spec = importlib.util.spec_from_file_location('observer', Path(__file__).with_name('observe-log-gui-soak.py'))
observer = importlib.util.module_from_spec(spec)
spec.loader.exec_module(observer)

class NativeReportTests(unittest.TestCase):
    def setUp(self):
        self.receipt = {'plan': {'ID': 'owned', 'DurationSeconds': 120}}
        self.result = {'Complete': True, 'Validated': True, 'ID': 'owned', 'PID': 44,
                       'ElapsedSeconds': 120.5, 'Ticks': 120, 'Draws': 300,
                       'MaxTickGapSeconds': 2, 'MaxDrawGapSeconds': 2, 'ReferenceChecks': 2}
        self.samples = [{'elapsedSeconds': t, 'pid': 44, 'rssBytes': 100 << 20,
                         'generated': t * 10, 'publishedCurrentMaxID': t * 10,
                         'policy': {'Level': 'debug', 'Save': True, 'CaptureGit': True,
                                    'FileMiB': 8, 'Files': 8, 'Days': 7, 'OutputKiB': 1024},
                         'storage': {'Dropped': 0, 'Saving': True}}
                        for t in (1, 61, 121)]

    def accepted(self, result=None, samples=None):
        return observer.evaluate(self.receipt, result or self.result,
                                 self.samples if samples is None else samples)['validated']

    def test_complete(self):
        self.assertTrue(self.accepted())

    def test_incomplete_or_wrong_run(self):
        for key, value in [('Complete', False), ('ID', 'other'), ('ElapsedSeconds', 100),
                           ('Ticks', 50), ('Draws', 10), ('MaxTickGapSeconds', 91),
                           ('MaxDrawGapSeconds', 91), ('ReferenceChecks', 0)]:
            with self.subTest(key=key):
                result = {**self.result, key: value}
                self.assertFalse(self.accepted(result=result))

    def test_missing_or_discontinuous_samples(self):
        self.assertFalse(self.accepted(samples=[]))
        for key, value in [('pid', 45), ('rssBytes', 0), ('issues', ['bad']),
                           ('storage', {'Dropped': 1, 'Saving': True}),
                           ('storage', {'Failure': 'bad', 'Saving': True}),
                           ('storage', {'Saving': False}), ('policy', {}),
                           ('publishedCurrentMaxID', 0)]:
            with self.subTest(key=key, value=value):
                samples = copy.deepcopy(self.samples)
                samples[1][key] = value
                self.assertFalse(self.accepted(samples=samples))
        samples = copy.deepcopy(self.samples)
        samples[1]['elapsedSeconds'] = 100
        self.assertFalse(self.accepted(samples=samples))

if __name__ == '__main__':
    unittest.main()
