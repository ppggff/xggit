#!/usr/bin/env python3
"""Review the exact source and artifacts that will be sent to a public remote."""

import argparse
from functools import partial
import hashlib
import json
import os
from pathlib import Path
import posixpath
import re
import stat
import subprocess
import sys
import tarfile
import tempfile
from urllib.parse import urlsplit
import zipfile


ROOT = Path(__file__).resolve().parents[1]
MAIN = "refs/heads/main"
PROJECT = "ppggff/xggit"
PUBLIC_AUTHOR = "2892417+ppggff@users.noreply.github.com"
VERSION_PATTERN = r"(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)"
TAG = re.compile(rf"refs/tags/v({VERSION_PATTERN})")
OID = re.compile(r"[0-9a-f]{40}|[0-9a-f]{64}")
MAX_FILE = 128 * 1024 * 1024
MAX_ARCHIVE = 256 * 1024 * 1024
MAX_ENTRIES = 20_000
RULES = {
    "private key": rb"-----BEGIN (?:[A-Z0-9]+ )*PRIVATE KEY-----|AGE-SECRET-KEY-1[0-9A-Z]{20,}",
    "provider token": rb"gh[pousr]_[A-Za-z0-9]{25,}|github_pat_[A-Za-z0-9_]{30,}|"
                      rb"(?:AKIA|ASIA)[A-Z0-9]{16}|xox[baprs]-[A-Za-z0-9-]{12,}|"
                      rb"AIza[A-Za-z0-9_-]{35}|sk-(?:live|proj|ant)-[A-Za-z0-9_-]{20,}",
    "credentialed URL": rb"https?://[^\s/@:\"']+:[^\s/@\"']+@[^\s/@\"']+",
    "credential literal": rb"(?i)\b(?:password|passwd|client_secret|api[_-]?key|access[_-]?token|"
                          rb"private[_-]?key)\s*[:=]\s*[\"'][^\"'\s]{8,}[\"']",
    "personal home path": rb"/(?:Users|home)/(?!example(?:/|\b))[A-Za-z0-9_.-]+(?=/)",
    "private network address": rb"(?i)(?:(?:https?|ssh|git)://|[A-Za-z0-9_.-]+@)"
                               rb"(?:[A-Za-z0-9.-]+\.(?:local|internal|lan)(?=[:/\s\"']|$)"
                               rb"|(?:10(?:\.\d{1,3}){2}|192\.168\.\d{1,3}|172\.(?:1[6-9]|2\d|3[01])\.\d{1,3})\.\d{1,3}\b)",
}
RULES = {label: re.compile(pattern) for label, pattern in RULES.items()}
PRIVATE_NAMES = re.compile(
    r"(?:^|/)(?:\.git|\.ssh|\.aws|\.codex|rollbacks?|diagnostics|volumehistory|"
    r"qa-state|native-state|acceptance-state|docs/(?:evidence|measurements|screenshots)|"
    r"benchmarks/(?:results|fixtures))(?:/|$)|"
    r"(?:^|/)(?:\.env(?:\.(?!(?:example|sample)$)[^/]*)?|"
    r"(?:settings|session|paired-snapshot|operations|history|catalog|connections|credentials)\.json|"
    r"id_(?:rsa|ed25519|dsa|ecdsa)(?!\.pub$)[^/]*|"
    r"[^/]*(?:credentials|secrets|token)[^/]*\.json)$|"
    r"\.(?:p12|pfx|key|keystore|db(?:-[^/]*)?|sqlite(?:3|-[^/]*)?|shidx|jsonl|log|activity\.json)$",
    re.I,
)


def git(*args):
    return subprocess.check_output(["git", *args], cwd=ROOT)


def push_url(remote):
    url = git("remote", "get-url", "--push", remote).decode().strip()
    parsed = urlsplit(url)
    if parsed.scheme in {"http", "https"} and parsed.username is not None:
        raise ValueError("Use a Git credential helper instead of credentials in the remote URL.")
    return url


def remote_main(url):
    output = git("ls-remote", "--exit-code", "--refs", url, MAIN)
    oid, ref = output.decode().split()
    if ref != MAIN or not OID.fullmatch(oid):
        raise ValueError("Could not identify the remote main commit.")
    return oid


def digest(data):
    return hashlib.sha256(data).hexdigest()


def policy():
    return digest(Path(__file__).read_bytes())


def review_id(details):
    return digest(json.dumps(details, sort_keys=True).encode())


def record_path(url, commit, version=None):
    name = f"release-{version}.json" if version is not None else "source.json"
    return ROOT / ".cache/public-review" / digest(url.encode()) / commit / name


def safe_label(label):
    value = label.encode(errors="replace")
    for pattern in RULES.values():
        value = pattern.sub(b"[redacted]", value)
    return ascii(value.decode(errors="replace"))


def findings(label, data, issues):
    for kind, pattern in RULES.items():
        for match in pattern.finditer(data):
            line = data.count(b"\n", 0, match.start()) + 1
            issues.append(f"{safe_label(label)}:{line}: {kind}")
            break


def check_name(path, label, issues):
    if PRIVATE_NAMES.search(path):
        issues.append(f"{safe_label(label)}: private data or credential filename")
    findings(label, os.fsencode(path), issues)


def check_source(base, commit, issues):
    try:
        git("merge-base", "--is-ancestor", base, commit)
    except subprocess.CalledProcessError as error:
        raise ValueError("The reviewed commit must extend public main. Fetch the current main first.") from error
    seen = set()
    commits = git("rev-list", "--reverse", "--parents", f"{base}..{commit}").decode().splitlines()
    print(f"Review range: {base}..{commit} ({len(commits)} commits)", flush=True)
    for entry in commits:
        oid, *parents = entry.split()
        if not parents:
            issues.append(f"{oid[:12]}: unrelated repository history")
            continue
        changes = git("diff", "--no-renames", "--name-only", "--diff-filter=AMT", "-z", parents[0], oid, "--")
        print(f"  {oid}")
        for raw in changes.split(b"\0"):
            if not raw:
                continue
            path = os.fsdecode(raw)
            print("    " + safe_label(path))
            label = f"{oid[:12]}:{path}"
            check_name(path, label, issues)
            mode, kind, blob = git("ls-tree", "-z", oid, "--", f":(literal){path}").split(b"\t", 1)[0].split()
            if kind != b"blob" or mode == b"120000":
                issues.append(f"{safe_label(label)}: new or changed symlink or submodule")
                continue
            if blob in seen:
                continue
            seen.add(blob)
            if int(git("cat-file", "-s", blob)) > MAX_FILE:
                issues.append(f"{safe_label(label)}: file too large for the local scanner")
            else:
                findings(label, git("cat-file", "blob", blob), issues)
        findings(f"{oid[:12]} commit metadata", git("cat-file", "commit", oid), issues)


def check_archive(name, entries, roots, issues):
    total = 0
    seen = set()
    for index, (path, size, read, is_link) in enumerate(entries, 1):
        label = f"{name}:{path}"
        parts = path.rstrip("/").split("/")
        total += size
        if index > MAX_ENTRIES or total > MAX_ARCHIVE:
            issues.append(f"{name}: archive exceeds review limits")
            return
        if (parts[0] not in roots or any(part in {"", ".", ".."} or "\\" in part for part in parts)
                or size < 0 or size > MAX_FILE or path.rstrip("/") in seen):
            issues.append(f"{safe_label(label)}: unsafe, duplicate or oversized archive entry")
            continue
        seen.add(path.rstrip("/"))
        check_name(path, label, issues)
        if read is None:
            continue
        data = read()
        if is_link:
            target = data.decode("utf-8", errors="replace")
            resolved = posixpath.normpath(posixpath.join(posixpath.dirname(path), target))
            if not resolved.startswith(parts[0] + "/") or "\\" in target:
                issues.append(f"{safe_label(label)}: bundle symlink leaves the archive root")
        findings(label, data, issues)
    print(f"Artifact review: {name}, {len(seen)} entries")


def tar_entries(archive, name, issues):
    for member in archive:
        if member.pax_headers:
            findings(f"{name}:{member.name} metadata", json.dumps(member.pax_headers).encode(), issues)
        if member.isdir():
            yield member.name, 0, None, False
        elif member.issym():
            link = member.linkname.encode()
            yield member.name, len(link), lambda: link, True
        elif member.isfile():
            def read():
                with archive.extractfile(member) as stream:
                    return stream.read(MAX_FILE + 1)
            yield member.name, member.size, read, False
        else:
            raise ValueError("Update archive contains an unsupported entry type.")


def check_artifacts(artifacts, sums, issues):
    for name, expected in sorted(sums.items()):
        path = artifacts / name
        with path.open("rb") as stream:
            if os.fstat(stream.fileno()).st_size > MAX_ARCHIVE:
                issues.append(f"{name}: asset too large for local review")
                continue
            if hashlib.file_digest(stream, "sha256").hexdigest() != expected:
                issues.append(f"{name}: asset hash does not match the preparation record")
                continue
            stream.seek(0)
            if name.endswith(".zip"):
                with zipfile.ZipFile(stream) as archive:
                    findings(name, archive.comment, issues)
                    for item in archive.infolist():
                        findings(f"{name}:{item.filename} metadata", item.extra + item.comment, issues)
                    entries = ((item.filename, item.file_size, None if item.is_dir() else partial(archive.read, item),
                                stat.S_ISLNK(item.external_attr >> 16)) for item in archive.infolist())
                    check_archive(name, entries, {"xggit.app", "__MACOSX"}, issues)
            elif name.endswith(".tar.gz"):
                with tarfile.open(fileobj=stream, mode="r|gz") as archive:
                    check_archive(name, tar_entries(archive, name, issues), {"xggit.app"}, issues)
            else:
                contents = stream.read(MAX_FILE + 1)
                if len(contents) > MAX_FILE:
                    issues.append(f"{name}: asset too large for local review")
                else:
                    findings(name, contents, issues)
            stream.seek(0)
            if hashlib.file_digest(stream, "sha256").hexdigest() != expected:
                issues.append(f"{name}: asset changed while it was being reviewed")


def inspect(url, commit, release=None, artifacts=None):
    base = remote_main(url)
    issues = []
    check_source(base, commit, issues)
    details = {"remote": digest(url.encode()), "base": base, "commit": commit, "policy": policy()}
    if release is not None:
        check_artifacts(artifacts, release["sha256"], issues)
        details["release"] = release
    if issues:
        raise ValueError("Public review blocked:\n  " + "\n  ".join(issues))
    print(f"Review ID: {review_id(details)}", flush=True)
    return details


def save_record(path, details):
    path.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.NamedTemporaryFile(dir=path.parent, mode="w", delete=False) as pending:
        json.dump(details, pending, sort_keys=True)
    Path(pending.name).replace(path)


def record(url, details, reviewed):
    if reviewed != review_id(details):
        raise ValueError("Review ID changed. Inspect the current source and artifacts before recording approval.")
    source = {key: value for key, value in details.items() if key != "release"}
    save_record(record_path(url, details["commit"]), source)
    if "release" in details:
        version = details["release"]["version"]
        save_record(record_path(url, details["commit"], version), details)
    print("Recorded public content review for " + details["commit"][:12], flush=True)


def load_record(url, commit, version=None):
    path = record_path(url, commit, version)
    if not path.is_file():
        raise ValueError("Missing public review for this exact commit. Run and record the local review first.")
    details = json.loads(path.read_text())
    if (details["remote"] != digest(url.encode()) or details["commit"] != commit
            or details["policy"] != policy() or not OID.fullmatch(details["base"])):
        raise ValueError("The recorded public review no longer matches the repository, commit, or scanner.")
    return details


def require_release(url, commit, release):
    details = load_record(url, commit, release["version"])
    if details.get("release") != release:
        raise ValueError("Release notes, version, build, or artifacts differ from the public review.")
    if remote_main(url) not in {details["base"], commit}:
        raise ValueError("Public main moved after review. Inspect the new range before publishing.")
    return details["base"]


def validate_tag(tag_oid, version, commit):
    header, _, message = git("cat-file", "tag", tag_oid).partition(b"\n\n")
    target = f"object {commit}\ntype commit\ntag v{version}\n".encode()
    tagger = re.escape(f"tagger ppggff <{PUBLIC_AUTHOR}>".encode())
    if (not re.fullmatch(tagger + rb" \d+ [+-]\d{4}", header.removeprefix(target))
            or message.rstrip(b"\n") != f"xggit {version}".encode()):
        raise ValueError("The annotated tag metadata does not match the reviewed release.")


def pre_push(remote, url, lines):
    updates = [line.split() for line in lines if line.strip()]
    main_targets = {oid for _, oid, ref, _ in updates if ref == MAIN}
    for _, local, ref, old in updates:
        if not OID.fullmatch(local) or not int(local, 16):
            raise ValueError("Only reviewed updates to main and new release tags can be pushed.")
        if ref == MAIN:
            if load_record(url, local)["base"] != old:
                raise ValueError("Remote main differs from the reviewed base. Review the new range.")
            git("merge-base", "--is-ancestor", old, local)
        elif (tag := TAG.fullmatch(ref)) and not int(old, 16):
            commit = git("rev-parse", f"{local}^{{commit}}").decode().strip()
            release = load_record(url, commit, tag[1]).get("release")
            if not release or release["version"] != tag[1] or (main_targets and main_targets != {commit}):
                raise ValueError("The new release tag does not match the reviewed release.")
            if not main_targets:
                tracked_main = git("for-each-ref", "--format=%(objectname)",
                                   f"refs/remotes/{remote}/main").decode().strip()
                if tracked_main != commit:
                    raise ValueError("Push the reviewed main and tag together, or fetch the published main first.")
            validate_tag(local, tag[1], commit)
        else:
            raise ValueError("Only reviewed updates to main and new release tags can be pushed.")


def main():
    if len(sys.argv) == 4 and sys.argv[1] == "pre-push":
        pre_push(sys.argv[2], sys.argv[3], sys.stdin)
        return
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--commit", default="HEAD")
    parser.add_argument("--record-reviewed", metavar="REVIEW_ID")
    args = parser.parse_args()
    commit = git("rev-parse", "--verify", "--end-of-options", args.commit + "^{commit}").decode().strip()
    url = push_url("origin")
    details = inspect(url, commit)
    if args.record_reviewed:
        record(url, details, args.record_reviewed)


if __name__ == "__main__":
    try:
        main()
    except (ValueError, KeyError, OSError, RuntimeError, tarfile.TarError, zipfile.BadZipFile, subprocess.CalledProcessError) as error:
        print(f"public review: {error}", file=sys.stderr)
        sys.exit(1)
