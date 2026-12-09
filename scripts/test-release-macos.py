#!/usr/bin/env python3
"""Offline regression tests for the release preparation and resume paths."""

from argparse import Namespace
from contextlib import redirect_stderr, redirect_stdout
import importlib.util
import io
import os
from pathlib import Path
import subprocess
import tarfile
import tempfile
import unittest
from unittest.mock import patch
import zipfile

spec = importlib.util.spec_from_file_location("release_macos", Path(__file__).with_name("release-macos.py"))
release = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release)


class ReleaseTests(unittest.TestCase):
    def test_installer_notes_must_match_release_markdown(self):
        with tempfile.TemporaryDirectory() as name:
            installer = Path(name) / "xggit.zip"
            notes = "# Changes\n\n- 本版本的说明\n"
            with zipfile.ZipFile(installer, "w") as output:
                output.writestr(release.BUNDLED_NOTES, notes.encode("utf-8"))
            release.verify_bundled_notes(installer, notes)
            with self.assertRaisesRegex(ValueError, "Markdown does not match"):
                release.verify_bundled_notes(installer, notes.replace("Changes", "Release"))
            with zipfile.ZipFile(installer, "w"):
                pass
            with self.assertRaisesRegex(ValueError, "missing bundled release notes"):
                release.verify_bundled_notes(installer, notes)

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
            if args == ("./scripts/build-macos.sh",):
                self.assertEqual(Path(kwargs["env"]["XGGIT_RELEASE_NOTES"]).read_bytes(), b"notes")
            if "./cmd/releasectl" in args and "pack" in args:
                self.assertEqual(args[args.index("--notes") + 1].read_bytes(), b"notes")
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

    def test_cask_changes_only_version_and_hash(self):
        with tempfile.TemporaryDirectory() as name:
            tap = Path(name)
            file = tap / release.CASK
            file.parent.mkdir()
            old = f'cask "xggit" do\n  version "0.1.1"\n  sha256 "{"a" * 64}"\n  app "xggit.app"\nend\n'
            file.write_text(old)
            self.assertTrue(release.update_cask(tap, "0.1.2", "b" * 64))
            self.assertEqual(file.read_text(), old.replace("0.1.1", "0.1.2").replace("a" * 64, "b" * 64))
            self.assertFalse(release.update_cask(tap, "0.1.2", "b" * 64))
            with self.assertRaisesRegex(ValueError, "different checksum"):
                release.update_cask(tap, "0.1.2", "c" * 64)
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


class CaskPublicationTests(unittest.TestCase):
    version = "0.1.2"
    checksum = "b" * 64
    other_cask = Path("Casks/ccsessions.rb")

    def setUp(self):
        root = Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.remote = root / "remote.git"
        self.writer = root / "writer"
        self.work = root / "publish"
        self.work.mkdir()
        self.git("init", "--quiet", "--bare", "--initial-branch=master", self.remote, cwd=root)
        self.git("clone", "--quiet", self.remote, self.writer, cwd=root)
        (self.writer / release.CASK).parent.mkdir()
        (self.writer / release.CASK).write_text(
            f'cask "xggit" do\n  version "0.1.1"\n  sha256 "{"a" * 64}"\nend\n', encoding="utf-8")
        (self.writer / self.other_cask).write_text("initial\n", encoding="utf-8")
        self.commit_writer()

    def git(self, *args, cwd=None, env=None):
        env = {**(env or os.environ), "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1"}
        return subprocess.run(("git", *args), cwd=cwd or self.writer, env=env, capture_output=True,
                              check=True, text=True).stdout.strip()

    def commit_writer(self, branch="master"):
        self.git("add", "--", release.CASK, self.other_cask)
        self.git("-c", "user.name=Tap writer", "-c", "user.email=writer@example.com", "commit", "-m", "Update tap")
        self.git("push", "origin", f"HEAD:refs/heads/{branch}")
        return self.git("rev-parse", "HEAD")

    def read_public(self, file):
        return self.git("show", f"master:{file}", cwd=self.remote)

    def publish(self, during_verification):
        def local_command(*args, cwd=release.ROOT, env=None, capture=False):
            if args[:2] == ("git", "clone"):
                self.assertEqual(args[-2], f"https://github.com/{release.TAP}.git")
                return self.git(*args[1:-2], self.remote, args[-1], cwd=cwd, env=env)
            if args[0] == "gh":
                self.assertEqual(args[-1], f"repos/{release.TAP}/contents/{release.CASK}?ref=master")
                return self.read_public(release.CASK)
            self.assertEqual(args[0], "git")
            if args[1] == "push":
                check_local_remote(release.TAP, cwd)
            return self.git(*args[1:], cwd=cwd, env=env)

        def check_local_remote(repo, cwd):
            self.assertEqual(repo, release.TAP)
            self.assertEqual(self.git("remote", "get-url", "--push", "origin", cwd=cwd), str(self.remote))

        with (patch.object(release, "run", side_effect=local_command),
              patch.object(release, "check_remote", side_effect=check_local_remote),
              patch.object(release, "verify_cask", side_effect=during_verification),
              redirect_stdout(io.StringIO()), redirect_stderr(io.StringIO())):
            release.publish_cask({"version": self.version}, {release.package_names(self.version)[0]: self.checksum}, self.work)

    def test_retry_preserves_concurrent_tap_changes(self):
        concurrent_commits = []
        checked = []

        def verify(tap, version, checksum, work):
            checked.append((tap / release.CASK).read_text(encoding="utf-8"))
            if not concurrent_commits:
                (self.writer / self.other_cask).write_text("concurrent\n", encoding="utf-8")
                cask = self.writer / release.CASK
                cask.write_text(cask.read_text(encoding="utf-8").replace("end\n", '  app "xggit.app"\nend\n'),
                                encoding="utf-8")
                concurrent_commits.append(self.commit_writer())

        self.publish(verify)
        self.assertEqual(len(checked), 2)
        self.assertEqual(self.git("rev-parse", "master^", cwd=self.remote), concurrent_commits[0])
        self.assertEqual(self.git("diff", "--name-only", "master^", "master", cwd=self.remote), str(release.CASK))
        self.assertEqual(self.read_public(self.other_cask), "concurrent")
        self.assertEqual(self.read_public(release.CASK), checked[1].strip())
        self.assertIn('app "xggit.app"', checked[1])
        self.assertIn(f'version "{self.version}"', checked[1])
        self.assertIn(f'sha256 "{self.checksum}"', checked[1])
        self.assertEqual(list(self.work.iterdir()), [])

    def test_retry_accepts_already_published_cask(self):
        def verify(tap, version, checksum, work):
            self.assertTrue(release.update_cask(self.writer, version, checksum))
            self.commit_writer()

        self.publish(verify)
        self.assertEqual(self.git("rev-parse", "master", cwd=self.remote), self.git("rev-parse", "HEAD"))

    def test_retry_when_remote_ref_moves_during_receive(self):
        (self.writer / self.other_cask).write_text("concurrent during receive\n", encoding="utf-8")
        concurrent = self.commit_writer("concurrent")
        hook = self.remote / "hooks/update"
        hook.write_text(
            '#!/bin/sh\n'
            'if test "$1" = refs/heads/master && test "$(git rev-parse refs/heads/concurrent)" != "$2"; then\n'
            '    git update-ref refs/heads/master refs/heads/concurrent "$2"\n'
            'fi\n', encoding="utf-8")
        hook.chmod(0o755)
        checked = []

        self.publish(lambda tap, *args: checked.append(tap))
        self.assertEqual(len(checked), 2)
        self.assertEqual(self.git("rev-parse", "master^", cwd=self.remote), concurrent)
        self.assertEqual(self.read_public(self.other_cask), "concurrent during receive")

    def test_concurrent_updates_have_a_retry_limit(self):
        commits = []

        def verify(tap, version, checksum, work):
            (self.writer / self.other_cask).write_text(f"change {len(commits)}\n", encoding="utf-8")
            commits.append(self.commit_writer())

        with self.assertRaisesRegex(ValueError, "moved during all 3 attempts"):
            self.publish(verify)
        self.assertEqual(len(commits), 3)
        self.assertEqual(self.git("rev-parse", "master", cwd=self.remote), commits[-1])
        self.assertIn('version "0.1.1"', self.read_public(release.CASK))

    def test_hook_rejection_is_reported_without_retry(self):
        hook = self.remote / "hooks/pre-receive"
        hook.write_text("#!/bin/sh\nexit 1\n", encoding="utf-8")
        hook.chmod(0o755)
        checked = []

        with self.assertRaises(subprocess.CalledProcessError) as error:
            self.publish(lambda *args: checked.append(args[0]))
        self.assertIn("pre-receive hook declined", error.exception.stdout)
        self.assertEqual(len(checked), 1)


if __name__ == "__main__":
    unittest.main()
