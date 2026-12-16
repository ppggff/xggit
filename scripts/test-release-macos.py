#!/usr/bin/env python3
"""Offline regression tests for the release preparation and resume paths."""

from argparse import Namespace
from contextlib import redirect_stderr, redirect_stdout
import importlib.util
import io
import os
from pathlib import Path
import shutil
import subprocess
import sys
import tarfile
import tempfile
import unittest
from unittest.mock import patch
import zipfile

import public_review

spec = importlib.util.spec_from_file_location("release_macos", Path(__file__).with_name("release-macos.py"))
release = importlib.util.module_from_spec(spec)
spec.loader.exec_module(release)


class ReleaseTests(unittest.TestCase):
    def test_real_cli_offline_help_and_guide_through_homebrew_link(self):
        with tempfile.TemporaryDirectory() as name:
            binary = Path(name) / "xggitctl"
            release.run("./scripts/go.sh", "build", "-o", binary, "./cmd/xggitctl")
            link = Path(name) / "bin" / "xggitctl"
            link.parent.mkdir()
            link.symlink_to(binary)
            release.verify_cli(link)

    def test_cli_probe_rejects_an_incomplete_help_or_guide(self):
        with patch.object(release, "run", return_value="Usage: xggitctl"):
            with self.assertRaisesRegex(ValueError, "help is incomplete"):
                release.verify_cli("xggitctl")
        help_text = "xggitctl [--instance UUID] COMMAND\nguide status history latest ui filter set"
        with patch.object(release, "run", side_effect=[help_text, "{}"]):
            with self.assertRaisesRegex(ValueError, "guide is incomplete"):
                release.verify_cli("xggitctl")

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
        with (patch.object(release, "check_remote"), patch.object(release, "release_review"),
              patch.object(public_review, "require_release", return_value="base"),
              patch.object(release, "reviewed_assets"),
              patch.object(release, "verify_previous_release"), patch.object(release, "push_source"),
              patch.object(release, "release_by_tag", return_value=draft),
              patch.object(release, "github_json", return_value={"tag_name": "v0.1.3"}),
              patch.object(release, "run") as command):
            with self.assertRaisesRegex(ValueError, "advanced before release promotion"):
                release.publish_release(args, {"version": "0.1.2"}, "notes", {"sample.zip": "one"}, "base", Path("example"))
            command.assert_not_called()


class PublicReviewTests(unittest.TestCase):
    def setUp(self):
        self.root = Path(self.enterContext(tempfile.TemporaryDirectory())).resolve()
        self.repo = self.root / "repo"
        self.remote = self.root / "remote.git"
        self.repo.mkdir()
        self.enterContext(patch.dict(os.environ, {"GIT_ALLOW_PROTOCOL": "file", "GIT_CONFIG_GLOBAL": os.devnull,
                                                "GIT_CONFIG_NOSYSTEM": "1"}))
        self.enterContext(patch.object(public_review, "ROOT", self.repo))
        self.git("init", "--quiet", "--bare", "--initial-branch=main", self.remote)
        self.git("init", "--quiet", "--initial-branch=main")
        self.git("config", "user.name", "ppggff")
        self.git("config", "user.email", public_review.PUBLIC_AUTHOR)
        self.git("remote", "add", "origin", self.remote)
        self.write(".gitignore", ".cache/\n__pycache__/\n")
        self.base = self.commit("Seed public main")
        self.git("push", "origin", "main")
        for file in ("scripts/public_review.py", ".githooks/pre-push"):
            (self.repo / file).parent.mkdir(exist_ok=True)
            shutil.copy2(release.ROOT / file, self.repo / file)
        self.target = self.commit("Add public review")
        self.git("config", "core.hooksPath", ".githooks")
        self.origin = str(self.remote)

    def git(self, *args, error=None, cwd=None):
        proc = subprocess.run(("git", *args), cwd=cwd or self.repo, text=True, capture_output=True)
        if error:
            self.assertNotEqual(proc.returncode, 0)
            self.assertIn(error, proc.stderr)
        else:
            self.assertEqual(proc.returncode, 0, proc.stderr)
        return proc.stdout.strip()

    def write(self, name, text):
        (self.repo / name).write_text(text)

    def commit(self, message):
        self.git("add", ".")
        self.git("commit", "--quiet", "-m", message)
        return self.git("rev-parse", "HEAD")

    def inspect(self, metadata=None, artifacts=None, record=False):
        with redirect_stdout(io.StringIO()):
            review = public_review.inspect(self.origin, self.target, metadata, artifacts)
            if record:
                public_review.record(self.origin, review, public_review.review_id(review))
            return review

    def test_push_gate_uses_actual_refs_and_requires_fresh_review(self):
        self.git("push", "origin", "main", error="Missing public review")
        self.inspect(record=True)
        self.git("push", "origin", "HEAD:refs/heads/extra", error="Only reviewed")
        self.git("tag", "-m", "xggit 9.0.0", "v9.0.0")
        self.git("push", "--atomic", "origin", "main", "refs/tags/v9.0.0", error="Missing public review")
        self.write("example.txt", "This commit arrived after review.\n")
        self.commit("Add an unreviewed file")
        self.git("push", "origin", "main", error="Missing public review")
        self.git("push", "origin", f"{self.target}:refs/heads/main")
        self.assertEqual(self.git("ls-remote", "origin", public_review.MAIN).split()[0], self.target)

    def test_scan_checks_intermediate_commits_and_omits_token_values(self):
        simulated = "gh" + "p_" + "Q" * 34
        self.write("discarded.txt", simulated)
        self.commit("Introduce a temporary fixture")
        (self.repo / "discarded.txt").unlink()
        self.target = self.commit("Remove the temporary fixture")
        with self.assertRaisesRegex(ValueError, "provider token") as failure:
            self.inspect()
        self.assertIn("discarded.txt", str(failure.exception))
        self.assertNotIn(simulated, str(failure.exception))

    def test_hook_rejects_changed_remote_base_even_on_fast_forward(self):
        intermediate = self.target
        self.write("extra.txt", "Public example.\n")
        self.target = self.commit("Advance the fixture")
        self.inspect(record=True)
        self.git("-c", "core.hooksPath=/dev/null", "push", "origin", f"{intermediate}:refs/heads/main")
        self.git("push", "origin", "main", error="Remote main differs from the reviewed base")

    def assets(self, entry="xggit.app/Contents/MacOS/xggit"):
        directory = self.root / "artifacts"
        directory.mkdir(exist_ok=True)
        names = release.package_names("9.0.0")
        with zipfile.ZipFile(directory / names[0], "w") as archive:
            archive.writestr(entry, "fixture")
        with tarfile.open(directory / names[1], "w:gz") as archive:
            member = tarfile.TarInfo(entry)
            member.size = 7
            archive.addfile(member, io.BytesIO(b"fixture"))
        for name in names[2:]:
            (directory / name).write_text("fixture")
        return directory, {name: release.digest(directory / name) for name in names}

    def test_both_archives_reject_private_state(self):
        directory, sums = self.assets("xggit.app/Contents/settings.json")
        issues = []
        with redirect_stdout(io.StringIO()):
            public_review.check_artifacts(directory, sums, issues)
        self.assertEqual(len(issues), 2)
        self.assertTrue(all("private data" in issue for issue in issues))
        self.assertTrue(any(".zip:" in issue for issue in issues))
        self.assertTrue(any(".tar.gz:" in issue for issue in issues))
        directory, sums = self.assets("xggit.app/../outside")
        issues = []
        with redirect_stdout(io.StringIO()):
            public_review.check_artifacts(directory, sums, issues)
        self.assertEqual(sum("unsafe" in issue for issue in issues), 2)

    def test_release_gates_before_writes_and_reuses_the_same_review_on_resume(self):
        artifacts, sums = self.assets()
        args = Namespace(commit=self.target, build=42, reviewed_range=None,
                         out=self.root / "candidate")
        source = args.out / "prepared/artifacts"
        source.parent.mkdir(parents=True)
        shutil.copytree(artifacts, source)
        profile = {"version": "9.0.0", "channel": "stable", "identifier": release.PUBLIC_ID,
                   "feed": release.FEED, "publicKey": "fixture"}
        metadata = release.release_review(args, profile, "notes", sums)
        with patch.object(release, "check_remote", return_value=self.origin), patch.object(release, "run") as command:
            with self.assertRaisesRegex(ValueError, "Missing public review"):
                release.publish_release(args, profile, "notes", sums, "base", self.root)
            command.assert_not_called()
        self.inspect(metadata, artifacts, record=True)
        for key, value in (("build", 43), ("profile_sha256", "changed"), ("notes_sha256", "changed"),
                           ("sha256", {**sums, release.MANIFEST: "changed"})):
            with self.assertRaisesRegex(ValueError, "differ from the public review"):
                public_review.require_release(self.origin, self.target, {**metadata, key: value})
        self.git("tag", "-m", "Changed tag message", "v9.0.0")
        self.git("push", "--atomic", "origin", "main", "refs/tags/v9.0.0", error="tag metadata does not match")
        self.git("tag", "-d", "v9.0.0")
        (source / release.MANIFEST).write_text("changed bytes")
        with patch.object(release, "check_remote", return_value=self.origin), patch.object(release, "run") as command:
            with self.assertRaisesRegex(ValueError, "asset changed after review"):
                release.publish_release(args, profile, "notes", sums, "base", self.root)
            command.assert_not_called()
        runner = release.run
        def run_in_fixture(*args, cwd=None, **kwargs):
            self.assertIn(cwd, (None, release.ROOT))
            return runner(*args, cwd=self.repo, **kwargs)

        with patch.object(release, "run", side_effect=run_in_fixture):
            release.push_source(self.origin, self.target, "v9.0.0", self.base)
            self.assertEqual(public_review.require_release(self.origin, self.target, metadata), self.base)
            release.push_source(self.origin, self.target, "v9.0.0", self.base)
        self.assertEqual(self.git("rev-parse", "refs/tags/v9.0.0^{commit}"), self.target)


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
