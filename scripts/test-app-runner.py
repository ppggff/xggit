"""Checks for the local Go suite runner. Uses synthetic test2json events."""
import json
from pathlib import Path
import runpy
import tempfile
import unittest
from unittest.mock import patch

runner = runpy.run_path(str(Path(__file__).with_name("test-app.py")))


class AppRunner(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.log = Path(tmp.name) / "events"

    def results(self, events):
        self.log.write_text("".join(json.dumps(dict(Action=act, Test=name, Output=msg)) + "\n"
                                    for act, name, msg in events))
        return runner["read_results"](self.log, ["TestOne"])

    def test_full_suite_environment(self):
        with patch.dict("os.environ", {"GOFLAGS": "-run=^$", "XGGIT_RECORD": "1",
                                       "XGGIT_TEST_SSH_HOST": "example", "GOCOVERDIR": "external",
                                       "GOCACHE": "system", "XGGIT_GO": "go"}):
            env = runner["test_environment"]()
        self.assertEqual(env["GOFLAGS"], "-count=1")
        self.assertEqual((env["GOCACHE"], env["XGGIT_GO"]), ("system", "go"))
        self.assertFalse({"XGGIT_RECORD","XGGIT_TEST_SSH_HOST","GOCOVERDIR"}.intersection(env))

    def test_default_jobs(self):
        for cores, load, want in ((10, 0, 6), (10, 9.9, 6), (10, 10, 3), (10, 60, 3),
                                  (64, 2, 6), (8, 1, 4), (4, 0, 3), (1, 0, 3)):
            self.assertEqual(runner["default_jobs"](cores, load), want, (cores, load))

    def test_exactly_once(self):
        parent = [("run", "TestOne", ""), ("pass", "TestOne", "")]
        child = [("run", "TestOne/a", ""), ("pass", "TestOne/a", "")]
        for events in (child, parent * 2, parent + child * 2, parent + child[:1],
                       parent + child[1:], [parent[0], *parent]):
            with self.assertRaises(RuntimeError):
                self.results(events)

    def test_children_and_skip_reasons(self):
        def skipped(reason):
            return self.results([("run", "TestOne", ""), ("run", "TestOne/a", ""),
                                 ("output", "TestOne/a", reason), ("skip", "TestOne/a", ""),
                                 ("pass", "TestOne", "")])
        before = skipped("needs fixture")
        self.assertEqual(before["TestOne/a"], ("skip", ("needs fixture",)))
        for changed in (skipped("needs network"), {"TestOne": ("pass", ())}):
            with self.assertRaises(RuntimeError):
                runner["compare"]((before, {}), (changed, {}))

    def test_coverage_uses_block_locations(self):
        a, b = ("pkg/a.go:3.4,3.9 1", "pkg/a.go:4.4,4.9 1")
        before, after = {a: 1, b: 0}, {a: 0, b: 1}
        for changed in (after, {a: 1}):
            with self.assertRaises(RuntimeError):
                runner["compare"](({}, before), ({}, changed))
        self.log.write_text(f"mode: set\n{a} 1\n{b} 0\n")
        runner["add_profile"](after, self.log)
        self.assertEqual(after, {a: 1, b: 1})
        for bad in ("mode: count\n", "mode: set\n", f"mode: set\n{a} 2\n"):
            self.log.write_text(bad)
            with self.assertRaises(RuntimeError):
                runner["add_profile"]({}, self.log)


if __name__ == "__main__":
    unittest.main()
