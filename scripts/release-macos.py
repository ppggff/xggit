#!/usr/bin/env python3
"""Prepare a signed xggit release and optionally publish it and its Homebrew cask."""

import argparse
import fcntl
import hashlib
import json
import os
from pathlib import Path
import plistlib
import re
import shutil
import stat
import subprocess
import sys
import tarfile
import tempfile
from urllib.parse import urlsplit
import zipfile

import public_review

ROOT = Path(__file__).resolve().parents[1]
PROJECT = public_review.PROJECT
TAP = "ppggff/homebrew-tap"
CASK = Path("Casks/xggit.rb")
CASK_PUSH_ATTEMPTS = 3
TARGET = "darwin-arm64"
MANIFEST = f"update-{TARGET}.json"
BUNDLED_NOTES = "xggit.app/Contents/Resources/ReleaseNotes.md"
FEED = f"https://github.com/{PROJECT}/releases/latest/download/{MANIFEST}"
PUBLIC_ID = "dev.xggit.desktop"
PUBLIC_AUTHOR = public_review.PUBLIC_AUTHOR
VERSION_PATTERN = public_review.VERSION_PATTERN


def run(*args, cwd=ROOT, env=None, capture=False):
    result = subprocess.run(args, cwd=cwd, env=env, check=True, text=True, capture_output=capture)
    return result.stdout.strip() if capture else None


def git(*args, cwd=ROOT):
    return run("git", *args, cwd=cwd, capture=True)


def digest(path):
    with path.open("rb") as stream:
        return hashlib.file_digest(stream, "sha256").hexdigest()


def fetch(url, destination):
    run("curl", "--fail", "--location", "--silent", "--show-error", "--retry", "2",
        "--max-time", "180", "-H", "Cache-Control: no-cache", "--output", destination, url)


def version_tuple(version):
    if re.fullmatch(VERSION_PATTERN, version) is None:
        raise ValueError(f"expected a three-part release version, got {version!r}")
    return tuple(map(int, version.split(".")))


def profile_base(profile):
    if profile["channel"] == "stable":
        if profile["feed"] != FEED or profile["identifier"] != PUBLIC_ID:
            raise ValueError("stable profile must use the public xggit feed and bundle identifier")
        return f"https://github.com/{PROJECT}/releases/download/v{profile['version']}"
    url = urlsplit(profile["feed"])
    if (profile["channel"] != "test" or not profile["identifier"].startswith("dev.xggit.qa.")
        or url.scheme != "http" or url.hostname != "127.0.0.1" or not url.port
        or url.username or url.password or url.query or url.fragment or not url.path.endswith("/" + MANIFEST)):
        raise ValueError("test profile must use a dedicated QA bundle identifier and the loopback manifest")
    return profile["feed"].rsplit("/", 1)[0]


def package_names(version):
    stem = f"xggit-{version}-{TARGET}"
    return stem + ".zip", stem + ".tar.gz", MANIFEST, "SHA256SUMS"


def verify_cli(binary):
    """Exercise the installed executable offline, without depending on the host language."""
    for lang in ("en", "zh"):
        help_text = run(binary, "--help", "--lang", lang, capture=True)
        headline, _, commands = help_text.partition("\n")
        if (not re.search(r"\bxggitctl\b", headline) or "--instance" not in headline
                or not all(name in commands for name in ("guide", "status", "history latest", "ui filter set"))):
            raise ValueError(f"xggitctl {lang} help is incomplete")
        guide = json.loads(run(binary, "guide", "--lang", lang, "--json", capture=True))
        if (not isinstance(guide, dict) or guide.get("schemaVersion") != 1
                or not isinstance(guide.get("guide"), str) or "ui find set" not in guide["guide"]):
            raise ValueError(f"xggitctl {lang} guide is incomplete")
        for body in (commands, guide["guide"]):
            if bool(re.search(r"[\u4e00-\u9fff]", body)) != (lang == "zh"):
                raise ValueError(f"xggitctl did not honor --lang {lang}")


def verify_bundle(bundle, profile, build, commit, env, source):
    values = plistlib.loads((bundle / "Contents/Info.plist").read_bytes())
    expected = {
        "CFBundleIdentifier": profile["identifier"], "CFBundleVersion": str(build),
        "XGGitVersion": profile["version"], "XGGitChannel": profile["channel"],
        "XGGitTarget": TARGET, "XGGitUpdateFeed": profile["feed"], "XGGitUpdateKey": profile["publicKey"],
    }
    if any(values.get(key) != value for key, value in expected.items()):
        raise ValueError("application metadata does not match release inputs")
    if values.get("XGGitStateDirectory") != env.get("XGGIT_TEST_STATE_DIR"):
        raise ValueError("application state directory does not match release inputs")
    run("codesign", "--verify", "--deep", "--strict", bundle)
    for name in ("xggit", "xggitctl"):
        binary = bundle / "Contents/MacOS" / name
        run("lipo", "-verify_arch", "arm64", binary)
        info = run("./scripts/go.sh", "version", "-m", binary, cwd=source, env=env, capture=True)
        if f"build\tvcs.revision={commit}" not in info or "build\tvcs.modified=false" not in info:
            raise ValueError(f"{name} is not a clean build of the release commit")
    verify_cli(bundle / "Contents/MacOS/xggitctl")


def verify_artifacts(directory, profile, notes, base):
    version = profile["version"]
    names = package_names(version)
    if {path.name for path in directory.iterdir()} != set(names):
        raise ValueError("unexpected files in artifact directory")
    run("./scripts/go.sh", "run", "./cmd/releasectl", "verify", "--dir", directory,
        "--version", version, "--target", TARGET, "--public-key", profile["publicKey"])
    manifest = json.loads((directory / MANIFEST).read_text())
    if manifest["url"] != base + "/" + names[1] or manifest.get("notes", "") != notes:
        raise ValueError("manifest URL or Markdown does not match release inputs")
    compare_bundles(directory / names[0], directory / names[1])
    verify_bundled_notes(directory / names[0], notes)
    return {name: digest(directory / name) for name in names}


def verify_bundled_notes(installer, notes):
    expected = notes.encode("utf-8")
    with zipfile.ZipFile(installer) as bundle:
        try:
            entry = bundle.getinfo(BUNDLED_NOTES)
        except KeyError as exc:
            raise ValueError("installer is missing bundled release notes") from exc
        if (stat.S_ISLNK(entry.external_attr >> 16) or entry.file_size != len(expected)
            or bundle.read(entry) != expected):
            raise ValueError("installer Markdown does not match release inputs")


def compare_bundles(installer, archive):
    """Match every installer file to the authenticated tar bundle before extraction."""
    with zipfile.ZipFile(installer) as zip_bundle, tarfile.open(archive, "r:gz") as tar_bundle:
        entries = {}
        for entry in zip_bundle.infolist():
            parts = entry.filename.rstrip("/").split("/")
            if any(part in ("", ".", "..") or "\\" in part for part in parts):
                raise ValueError("unsafe installer entry")
            if parts[0] == "__MACOSX" or entry.is_dir():
                continue  # ditto stores macOS resource fork metadata separately.
            if parts[0] != "xggit.app" or entry.filename in entries:
                raise ValueError("unexpected installer entry")
            entries[entry.filename] = entry
        for member in tar_bundle:
            if member.isdir():
                continue
            entry = entries.pop(member.name, None)
            mode = entry.external_attr >> 16 if entry else 0
            if entry is None or stat.S_ISLNK(mode) != member.issym():
                raise ValueError(f"installer entry differs: {member.name}")
            with zip_bundle.open(entry) as content:
                if member.issym():
                    link = member.linkname.encode("utf-8")
                    matches = entry.file_size == len(link) and content.read() == link
                else:
                    matches = False
                    if member.isfile() and member.size == entry.file_size:
                        with tar_bundle.extractfile(member) as signed:
                            matches = hashlib.file_digest(content, "sha256").digest() == hashlib.file_digest(signed, "sha256").digest()
            if not matches:
                raise ValueError(f"installer content differs: {member.name}")
        if entries:
            raise ValueError("installer contains files missing from the signed archive")


def test_source(source, env, channel):
    if channel == "stable":
        run("./scripts/go.sh", "test", "-timeout=25m", "./...", cwd=source, env=env)
        run("./scripts/go.sh", "vet", "./...", cwd=source, env=env)
    else:
        run("./scripts/go.sh", "test", "./cmd/releasectl", "./internal/commandaudit",
            "./internal/buildinfo", "./internal/updatesui", "./internal/updatesview", "./internal/updateexec", "./internal/selfupdate", cwd=source, env=env)
    run("./scripts/go.sh", "test", "./internal/app", "-run",
        "Test(EnglishCatalogCoversExplicitKeys|ReviewedCommandRoutes|NavigatorKindsHaveStableCommandMappings|UpdatesUICheckUsesActualOfferAndFailureWithoutQueryExecution|About.*)$",
        cwd=source, env=env)
    run("./scripts/go.sh", "run", "./scripts/command-contracts", cwd=source, env=env)
    run(sys.executable, "scripts/test-release-profile.py", cwd=source, env=env)
    run(sys.executable, "scripts/test-release-macos.py", cwd=source, env=env)


def prepare(args, profile, notes, base, inputs):
    output = args.out
    prepared = output / "prepared"
    receipt = prepared / "receipt.json"
    directory = prepared / "artifacts"
    if receipt.exists():
        actual = json.loads(receipt.read_text())
        if actual.get("inputs") != inputs or actual.get("sha256") != verify_artifacts(directory, profile, notes, base):
            raise ValueError("prepared artifacts do not match the requested release")
        return actual["sha256"]
    if prepared.exists():
        raise ValueError("preparation directory has no receipt")
    if args.key is None:
        raise ValueError("--key is required to prepare release artifacts")
    commit = inputs["commit"]
    with tempfile.TemporaryDirectory(prefix=".prepare-", dir=output) as name:
        work = Path(name)
        complete = work / "prepared"
        complete.mkdir()
        source = work / "source"
        run("git", "clone", "--quiet", "--no-hardlinks", "--no-checkout", ROOT, source)
        git("checkout", "--quiet", "--detach", commit, cwd=source)
        if profile["channel"] == "stable" and (source / "VERSION").read_text().strip() != profile["version"]:
            raise ValueError("the stable profile version must match VERSION in the release commit")
        (work / "profile.json").write_text(json.dumps(profile) + "\n")
        (work / "notes.md").write_text(notes, encoding="utf-8", newline="")
        (source / ".cache").mkdir()
        (source / ".cache/macos-build-number").write_text(f"{args.build - 1}\n")
        env = {**os.environ, "XGGIT_RELEASE_CONFIG": str(work / "profile.json"),
               "XGGIT_RELEASE_NOTES": str(work / "notes.md"), "XGGIT_REGISTER_APP": "0",
               "GOCACHE": os.environ.get("GOCACHE", str(ROOT / ".cache/go-build"))}
        env.pop("XGGIT_TEST_STATE_DIR", None)
        if args.test_state:
            env["XGGIT_TEST_STATE_DIR"] = str(args.test_state)
        test_source(source, env, profile["channel"])
        run("./scripts/build-macos.sh", cwd=source, env=env)
        bundle = source / "build/xggit.app"
        verify_bundle(bundle, profile, args.build, commit, env, source)
        pack = ["./scripts/go.sh", "run", "./cmd/releasectl", "pack", "--app", bundle, "--key", args.key,
                "--base-url", base, "--notes", work / "notes.md", "--out", complete / "artifacts"]
        if profile["channel"] == "test":
            pack.append("--allow-loopback")
        run(*pack, cwd=source, env=env)
        sums = verify_artifacts(complete / "artifacts", profile, notes, base)
        with tempfile.TemporaryDirectory(dir=work) as extract:
            run("/usr/bin/ditto", "-x", "-k", complete / "artifacts" / package_names(profile["version"])[0], extract)
            verify_bundle(Path(extract) / "xggit.app", profile, args.build, commit, env, source)
        (complete / "receipt.json").write_text(json.dumps({"inputs": inputs, "sha256": sums}, indent=2) + "\n")
        complete.rename(prepared)
    return sums


def github_json(endpoint, *args):
    return json.loads(run("gh", "api", endpoint, *args, capture=True))


def release_by_tag(tag):
    pages = github_json(f"repos/{PROJECT}/releases?per_page=50", "--paginate", "--slurp")
    return next((item for page in pages for item in page if item["tag_name"] == tag), None)


def verify_previous_release(profile, build, work):
    latest = github_json(f"repos/{PROJECT}/releases/latest")
    if not latest["tag_name"].startswith("v"):
        raise ValueError("unexpected published version")
    version = latest["tag_name"][1:]
    order = version_tuple(profile["version"])
    if order < version_tuple(version):
        raise ValueError("release version is older than the current stable version")
    if profile["version"] == version:
        return
    zip_name = package_names(version)[0]
    zip_url = f"https://github.com/{PROJECT}/releases/download/v{version}/{zip_name}"
    old_zip = work / "previous.zip"
    fetch(zip_url, old_zip)
    with zipfile.ZipFile(old_zip) as z:
        values = plistlib.loads(z.read("xggit.app/Contents/Info.plist"))
    if (values["XGGitVersion"] != version or values["XGGitUpdateFeed"] != profile["feed"]
        or values["XGGitUpdateKey"] != profile["publicKey"] or values["CFBundleIdentifier"] != profile["identifier"]
        or int(values["CFBundleVersion"]) >= build):
        raise ValueError("release must keep the current stable identity and trust settings and increase the build number")


def check_remote(repo, cwd=ROOT):
    origin = git("remote", "get-url", "--push", "origin", cwd=cwd)
    if origin not in (
        f"https://github.com/{repo}.git", f"git@github.com:{repo}.git",
    ):
        raise ValueError(f"origin does not match {repo}")
    return origin


def push_source(origin, commit, tag, reviewed_base):
    ref = "refs/tags/" + tag
    remote = {name: sha for sha, name in (
        line.split() for line in git("ls-remote", origin, public_review.MAIN, ref, ref + "^{}").splitlines()
    )}
    current = remote.get(public_review.MAIN)
    if current not in {reviewed_base, commit}:
        raise ValueError("remote main moved, review the new range before retrying")
    if ref in remote:
        if current != commit or remote.get(ref + "^{}") != commit:
            raise ValueError("public main and the annotated tag do not match the reviewed release")
        return
    # Releases can be retried with --commit even if the local main has since advanced.
    run("git", "merge-base", "--is-ancestor", commit, public_review.MAIN)
    run("git", "merge-base", "--is-ancestor", current, commit)
    run("git", "diff", "--check", f"{reviewed_base}..{commit}")
    if not git("tag", "--list", tag):
        run("git", "-c", "user.name=ppggff", "-c", f"user.email={PUBLIC_AUTHOR}", "-c", "tag.gpgSign=false",
            "tag", "-a", tag, commit, "-m", f"xggit {tag[1:]}")
    public_review.validate_tag(git("rev-parse", ref), tag[1:], commit)
    run("git", "-c", "push.followTags=false", "push", "--atomic",
        f"--force-with-lease={public_review.MAIN}:{current}", "origin",
        f"{commit}:{public_review.MAIN}", f"{ref}:{ref}")


def release_review(args, profile, notes, sums):
    fields = {key: profile[key] for key in ("version", "identifier", "channel", "feed", "publicKey")}
    return {"version": profile["version"], "build": args.build, "target": TARGET,
            "profile_sha256": public_review.review_id(fields),
            "notes_sha256": public_review.digest(notes.encode()), "sha256": sums}


def reviewed_assets(source, sums, work):
    # Use the verified copies for the uploads, even if the preparation directory changes later.
    copies = work / "reviewed-assets"
    copies.mkdir()
    for name, expected in sums.items():
        target = copies / name
        shutil.copyfile(source / name, target)
        if digest(target) != expected:
            raise ValueError(f"prepared asset changed after review: {name}")
    return copies


def publish_release(args, profile, notes, sums, base, work):
    version = profile["version"]
    tag = "v" + version
    origin = check_remote(PROJECT)
    reviewed_base = public_review.require_release(origin, args.commit, release_review(args, profile, notes, sums))
    if args.reviewed_range and args.reviewed_range != f"{reviewed_base}..{args.commit}":
        raise ValueError("--reviewed-range does not match the recorded public review")
    artifacts = reviewed_assets(args.out / "prepared/artifacts", sums, work)
    verify_previous_release(profile, args.build, work)
    push_source(origin, args.commit, tag, reviewed_base)
    release = release_by_tag(tag)
    if release is None:
        notes_path = work / "notes.md"
        notes_path.write_text(notes, encoding="utf-8", newline="")
        run("gh", "release", "create", tag, "--repo", PROJECT, "--verify-tag", "--draft",
            "--title", f"xggit {version}", "--notes-file", notes_path)
        release = release_by_tag(tag)
    if release is None or release["prerelease"] or release["body"] != notes:
        raise ValueError("GitHub release type or Markdown does not match release inputs")
    assets = {item["name"]: item for item in release["assets"]}
    if assets.keys() - sums.keys():
        raise ValueError("GitHub release already contains unexpected assets")
    upload_missing_assets(tag, release, assets, sums, artifacts)
    release = release_by_tag(tag)
    if release is None or {item["name"]: item.get("digest") for item in release["assets"]} != {
        name: "sha256:" + value for name, value in sums.items()
    }:
        raise ValueError("GitHub asset digests do not match verified local files")
    if release["draft"]:
        latest_tag = github_json(f"repos/{PROJECT}/releases/latest")["tag_name"]
        if version_tuple(latest_tag.removeprefix("v")) >= version_tuple(version):
            raise ValueError("latest stable version advanced before release promotion")
        run("gh", "release", "edit", tag, "--repo", PROJECT, "--draft=false", "--latest")
    latest = github_json(f"repos/{PROJECT}/releases/latest")
    if latest["tag_name"] != tag or latest["prerelease"] or latest["draft"]:
        raise ValueError("GitHub latest stable release is not the requested version")
    downloaded = work / "downloaded"
    downloaded.mkdir()
    for name in sums:
        fetch(profile["feed"] if name == MANIFEST else base + "/" + name, downloaded / name)
    if verify_artifacts(downloaded, profile, notes, base) != sums:
        raise ValueError("public release download does not match the verified local artifacts")
    print(latest["html_url"], flush=True)


def upload_missing_assets(tag, release, assets, sums, artifacts):
    for name, expected in sums.items():
        asset = assets.get(name)
        if asset and asset.get("digest") == "sha256:" + expected and asset["state"] == "uploaded":
            continue
        if not release["draft"] or asset and asset["state"] != "starter":
            raise ValueError(f"existing GitHub asset cannot be reused: {name}")
        if asset:
            run("gh", "api", "--method", "DELETE", f"repos/{PROJECT}/releases/assets/{asset['id']}")
        run("gh", "release", "upload", tag, artifacts / name, "--repo", PROJECT)


def update_cask(tap, version, checksum):
    file = tap / CASK
    old = file.read_text(encoding="utf-8")
    version_line = re.search(r'^  version "([^"]+)"$', old, re.M)
    hash_line = re.search(r'^  sha256 "([a-f0-9]{64})"$', old, re.M)
    if not version_line or not hash_line:
        raise ValueError("cask no longer uses the expected version and checksum fields")
    old_version = version_line[1]
    if version_tuple(version) < version_tuple(old_version):
        raise ValueError("Homebrew cask already points to a newer version")
    if old_version == version:
        if hash_line[1] != checksum:
            raise ValueError("same cask version has a different checksum")
        return False
    updated = old.replace(version_line[0], f'  version "{version}"', 1)
    updated = updated.replace(hash_line[0], f'  sha256 "{checksum}"', 1)
    file.write_text(updated, encoding="utf-8")
    return True


def verify_cask(tap, version, checksum, work):
    brew = shutil.which("brew")
    if brew is None:
        raise ValueError("Homebrew is needed for an isolated cask install")
    original = Path(run(brew, "--repository", capture=True))
    prefix = work / "brew"
    run("git", "clone", "--quiet", "--shared", "--no-tags", "--single-branch", original, prefix)
    vendor = Path("Library/Homebrew/vendor")
    run("/bin/cp", "-cR", str(original / vendor) + "/.", str(prefix / vendor) + "/")
    organization = prefix / "Library/Taps/ppggff"
    organization.mkdir(parents=True)
    test_tap = organization / "homebrew-tap"
    run("git", "clone", "--quiet", "--no-hardlinks", tap, test_tap)
    shutil.copyfile(tap / CASK, test_tap / CASK)
    git("remote", "set-url", "origin", f"https://github.com/{TAP}.git", cwd=test_tap)
    env = {**os.environ, "HOMEBREW_NO_AUTO_UPDATE": "1", "HOMEBREW_NO_ANALYTICS": "1"}
    for key, value in {"XDG_CONFIG_HOME": "config", "HOMEBREW_CACHE": "cache",
                       "HOMEBREW_LOGS": "logs", "HOMEBREW_TEMP": "tmp"}.items():
        directory = work / value
        directory.mkdir()
        env[key] = str(directory)
    apps = work / "Applications"
    apps.mkdir()
    tool = prefix / "bin/brew"
    run(tool, "trust", "--cask", "ppggff/tap/xggit", env=env)
    run(tool, "install", "--cask", f"--appdir={apps}", "ppggff/tap/xggit", env=env)
    app = apps / "xggit.app"
    run("codesign", "--verify", "--deep", "--strict", app)
    metadata = plistlib.loads((app / "Contents/Info.plist").read_bytes())
    if metadata.get("XGGitVersion") != version or not (prefix / "bin/xggitctl").is_symlink():
        raise ValueError("isolated cask did not install the requested app and CLI")
    zip_path = Path(run(tool, "--cache", "--cask", "ppggff/tap/xggit", env=env, capture=True))
    if digest(zip_path) != checksum:
        raise ValueError("Homebrew downloaded a different installer")
    verify_cli(prefix / "bin/xggitctl")


def push_cask(tap):
    ref = "refs/heads/master"
    refspec = f"{ref}:{ref}"
    try:
        output = run("git", "push", "--porcelain", "origin", refspec, cwd=tap,
                     env={**os.environ, "LC_ALL": "C"}, capture=True)
    except subprocess.CalledProcessError as exc:
        if exc.stdout:
            print(exc.stdout, end="", file=sys.stderr, flush=True)
        if exc.stderr:
            print(exc.stderr, end="", file=sys.stderr, flush=True)
        statuses = (exc.stdout or "").splitlines()
        reasons = (
            "[rejected] (fetch first)",
            "[rejected] (non-fast-forward)",
            "[remote rejected] (failed to update ref)",
            "[remote rejected] (incorrect old value provided)",
        )
        if not any(f"!\t{refspec}\t{reason}" in statuses for reason in reasons):
            raise
        remote_tip = git("ls-remote", "--exit-code", "--refs", "origin", ref, cwd=tap).split("\t")[0]
        if remote_tip == git("rev-parse", "HEAD^", cwd=tap):
            raise
        return False
    print(output, flush=True)
    return True


def publish_cask(profile, sums, work):
    version = profile["version"]
    checksum = sums[package_names(version)[0]]
    for attempt in range(1, CASK_PUSH_ATTEMPTS + 1):
        with tempfile.TemporaryDirectory(prefix="cask-", dir=work) as name:
            attempt_dir = Path(name)
            tap = attempt_dir / "tap"
            run("git", "clone", "--quiet", "--single-branch", "--branch", "master", f"https://github.com/{TAP}.git", tap)
            if update_cask(tap, version, checksum):
                verify_cask(tap, version, checksum, attempt_dir)
                check_remote(TAP, cwd=tap)
                git("add", "--", CASK, cwd=tap)
                if git("diff", "--cached", "--name-only", cwd=tap) != str(CASK):
                    raise ValueError("unexpected changes in the Homebrew tap")
                run("git", "-c", "user.name=ppggff", "-c", f"user.email={PUBLIC_AUTHOR}",
                    "commit", "-m", f"Update xggit to {version}", cwd=tap)
                if git("log", "-1", "--format=%ae %ce", cwd=tap) != f"{PUBLIC_AUTHOR} {PUBLIC_AUTHOR}":
                    raise ValueError("cask commit does not use the public identity")
                run("git", "log", "-1", "--format=fuller", "-p", cwd=tap)
                if not push_cask(tap):
                    if attempt < CASK_PUSH_ATTEMPTS:
                        print(f"Homebrew tap master moved. Retrying with a fresh clone ({attempt + 1}/{CASK_PUSH_ATTEMPTS}).",
                              flush=True)
                    continue
            expected = (tap / CASK).read_text(encoding="utf-8").strip()
            break
    else:
        raise ValueError(f"Homebrew tap master moved during all {CASK_PUSH_ATTEMPTS} attempts. "
                         "Rerun --publish with the same prepared release to finish the cask update.")
    public = run("gh", "api", "-H", "Accept: application/vnd.github.raw+json",
                 f"repos/{TAP}/contents/{CASK}?ref=master", capture=True)
    if public != expected:
        raise ValueError("public cask does not match the requested version and checksum")
    print(f"Homebrew cask verified for {version}", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--profile", type=Path, required=True)
    parser.add_argument("--notes", type=Path, required=True)
    parser.add_argument("--key", type=Path)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--build", type=int, required=True)
    parser.add_argument("--commit", default="HEAD")
    parser.add_argument("--test-state", type=Path, help="isolated state path for a test-channel app")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--publish", action="store_true", help="publish a prepared stable release and update the tap")
    mode.add_argument("--review", action="store_true", help="scan outgoing commits and any prepared release assets")
    mode.add_argument("--record-reviewed", metavar="REVIEW_ID", help="record the completed public content review")
    parser.add_argument("--reviewed-range", help="optional exact base..commit bound to the recorded public review")
    args = parser.parse_args()
    args.out = args.out.resolve()
    args.key = args.key.resolve() if args.key else None
    args.test_state = args.test_state.resolve() if args.test_state else None
    if sys.platform != "darwin" or os.uname().machine != "arm64" or args.build < 1:
        raise ValueError("an Apple Silicon Mac and a positive build number are required")
    if args.out.is_relative_to(ROOT) and not args.out.is_relative_to(ROOT / ".cache"):
        raise ValueError("use .cache or a directory outside the repository for release output")
    args.commit = git("rev-parse", "--verify", "--end-of-options", args.commit + "^{commit}")
    profile = json.loads(args.profile.read_text())
    version_tuple(profile["version"])
    base = profile_base(profile)
    public_mode = args.publish or args.review or args.record_reviewed
    if (public_mode and profile["channel"] != "stable") or (args.test_state and profile["channel"] != "test"):
        raise ValueError("public review and publishing require a stable profile; --test-state requires a test profile")
    if profile["channel"] == "test" and args.test_state is None:
        raise ValueError("test releases require an isolated --test-state directory")
    prepared = (args.out / "prepared/receipt.json").is_file()
    if (args.publish or args.record_reviewed) and not prepared:
        raise ValueError("prepare and review the release before recording or publishing")
    if args.review and not prepared:
        public_review.inspect(check_remote(PROJECT), args.commit)
        print(f"Planned tag: v{profile['version']} (xggit {profile['version']})")
        return
    raw_notes = args.notes.read_bytes()
    if not raw_notes.strip() or len(raw_notes) > 64 << 10:
        raise ValueError("release notes must contain up to 64 KiB of UTF-8 Markdown")
    notes = raw_notes.decode("utf-8").replace("\r\n", "\n")
    inputs = {"commit": args.commit, "profile": profile, "build": args.build,
              "notesSHA256": hashlib.sha256(raw_notes).hexdigest(), "testState": str(args.test_state or "")}
    args.out.mkdir(parents=True, exist_ok=True)
    with (args.out / ".release.lock").open("a") as lock:
        fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        sums = prepare(args, profile, notes, base, inputs)
        print(f"Prepared {profile['version']} from {args.commit} in {args.out / 'prepared/artifacts'}", flush=True)
        if args.publish:
            lock_dir = Path.home() / "Library/Application Support/xggit-release"
            lock_dir.mkdir(parents=True, exist_ok=True)
            with (lock_dir / "publication.lock").open("a") as publication:
                fcntl.flock(publication, fcntl.LOCK_EX | fcntl.LOCK_NB)
                with tempfile.TemporaryDirectory(prefix=".publish-", dir=args.out) as name:
                    work = Path(name)
                    publish_release(args, profile, notes, sums, base, work)
                    publish_cask(profile, sums, work)
        elif profile["channel"] == "stable":
            origin = check_remote(PROJECT)
            details = public_review.inspect(
                origin, args.commit, release_review(args, profile, notes, sums), args.out / "prepared/artifacts")
            print(f"Planned tag: v{profile['version']} (xggit {profile['version']})")
            if args.record_reviewed:
                public_review.record(origin, details, args.record_reviewed)


if __name__ == "__main__":
    try:
        main()
    except (KeyError, ValueError, OSError, RuntimeError, tarfile.TarError, zipfile.BadZipFile, subprocess.CalledProcessError) as exc:
        sys.exit(f"Release failed: {exc}")
