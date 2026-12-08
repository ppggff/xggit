#!/usr/bin/env python3
"""Offline regression tests for the release preparation and resume paths."""

from argparse import Namespace
import importlib.util
import io
from pathlib import Path
import tarfile
import tempfile
import unittest
from unittest.mock import patch
import zipfile

spec = importlib.util.spec_from_file_location("release_macos", Path(__file__).with_name("release-macos.py"))
release = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release)


class ReleaseTests(unittest.TestCase):
    def test_installer_must_match_authenticated_archive(self):
        with tempfile.TemporaryDirectory() as name:
            directory = Path(name)
            tar, zip_path = directory / "a.tar.gz", directory / "a.zip"
            entry = tarfile.TarInfo("xggit.app/Contents/MacOS/xggit")
            entry.size = 3
            with tarfile.open(tar, "w:gz") as output:
                output.addfile(entry, io.BytesIO(b"one"))
            for content in (b"one", b"two"):
                with zipfile.ZipFile(zip_path, "w") as output:
                    output.writestr(entry.name, content)
                if content == b"one":
                    release.compare_bundles(zip_path, tar)
                else:
                    with self.assertRaisesRegex(ValueError, "installer content differs"):
                        release.compare_bundles(zip_path, tar)

    def test_atomic_prepare_can_retry_after_interruption(self):
        def fake_run(*args, **kwargs):
            if args[:2] == ("git", "clone"):
                args[-1].mkdir()
            if "./cmd/releasectl" in args and "pack" in args:
                args[args.index("--out") + 1].mkdir()

        with tempfile.TemporaryDirectory() as name:
            out = Path(name)
            args = Namespace(out=out, key=out / "key", build=2, test_state=out / "state")
            profile = {"channel": "test", "version": "0.1.2"}
            inputs = {"commit": "abc"}
            sums = {"sample.zip": "checksum"}
            with (patch.object(release, "run", side_effect=fake_run), patch.object(release, "git"),
                  patch.object(release, "test_source"), patch.object(release, "verify_bundle"),
                  patch.object(release, "verify_artifacts", return_value=sums)):
                with patch.object(Path, "rename", side_effect=OSError("interrupted before commit")):
                    with self.assertRaisesRegex(OSError, "interrupted"):
                        release.prepare(args, profile, "notes", "base", inputs)
                self.assertFalse((out / "prepared").exists())
                self.assertEqual(release.prepare(args, profile, "notes", "base", inputs), sums)
                with patch.object(release, "run") as command:
                    self.assertEqual(release.prepare(args, profile, "notes", "base", inputs), sums)
                    command.assert_not_called()
                self.assertTrue((out / "prepared/receipt.json").exists())

    def test_interrupted_draft_upload_recovers_without_replacing_completed_asset(self):
        assets = {"complete": {"id": 1, "state": "uploaded", "digest": "sha256:one"},
                  "partial": {"id": 2, "state": "starter", "digest": None}}
        with patch.object(release, "run") as command:
            release.upload_missing_assets("v0.1.2", {"draft": True}, assets,
                                          {"complete": "one", "partial": "two"}, Path("artifacts"))
        self.assertEqual(command.call_count, 2)
        self.assertEqual(command.call_args_list[0].args[-1], "repos/ppggff/xggit/releases/assets/2")
        self.assertEqual(command.call_args_list[1].args[4], Path("artifacts/partial"))
        for draft in (True, False):
            with patch.object(release, "run") as command:
                with self.assertRaisesRegex(ValueError, "cannot be reused"):
                    release.upload_missing_assets("v0.1.2", {"draft": draft}, assets,
                                                  {"complete": "different"}, Path("artifacts"))
                command.assert_not_called()

    def test_cask_retry_changes_only_version_and_hash(self):
        with tempfile.TemporaryDirectory() as name:
            tap = Path(name)
            file = tap / release.CASK
            file.parent.mkdir()
            old = f'cask "xggit" do\n  version "0.1.1"\n  sha256 "{"a" * 64}"\n  app "xggit.app"\nend\n'
            file.write_text(old)
            self.assertTrue(release.update_cask(tap, "0.1.2", "b" * 64))
            self.assertEqual(file.read_text(), old.replace("0.1.1", "0.1.2").replace("a" * 64, "b" * 64))
            self.assertFalse(release.update_cask(tap, "0.1.2", "b" * 64))
            with self.assertRaisesRegex(ValueError, "newer"):
                release.update_cask(tap, "0.1.1", "a" * 64)

    def test_promotion_rechecks_latest_after_upload(self):
        args = Namespace(build=3, commit="abc", reviewed_range="base..abc", out=Path("example"))
        draft = {"draft": True, "prerelease": False, "body": "notes",
                 "assets": [{"name": "sample.zip", "state": "uploaded", "digest": "sha256:one"}]}
        with (patch.object(release, "verify_previous_release"), patch.object(release, "push_source"),
              patch.object(release, "release_by_tag", return_value=draft),
              patch.object(release, "github_json", return_value={"tag_name": "v0.1.3"}),
              patch.object(release, "run") as command):
            with self.assertRaisesRegex(ValueError, "advanced before release promotion"):
                release.publish_release(args, {"version": "0.1.2"}, "notes", {"sample.zip": "one"}, "base", Path("example"))
            command.assert_not_called()


if __name__ == "__main__":
    unittest.main()
