#!/usr/bin/env python3
"""Build the regular macOS acceptance app at its fixed path."""
from contextlib import contextmanager
import ctypes
import fcntl
import json
import os
from pathlib import Path
import plistlib
import shlex
import shutil
import subprocess
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
IDENTIFIER = "dev.xggit.qa"


@contextmanager
def exclusive_lock(path, busy):
    fd = os.open(path, os.O_NOFOLLOW | os.O_CREAT | os.O_RDWR, 0o600)
    try:
        try:
            fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise SystemExit(busy) from None
        yield
    finally:
        os.close(fd)


def ensure_directory(path):
    path.mkdir(mode=0o700, exist_ok=True)
    if path.is_symlink() or not path.is_dir():
        raise SystemExit(f"Expected a local directory: {path}")


def build_bundle(source, bundle, state, number):
    version = (ROOT / "VERSION").read_text().strip()
    contents = bundle / "Contents"
    shutil.copytree(source / "Resources", contents / "Resources", symlinks=True)
    (contents / "MacOS").mkdir()
    info = plistlib.loads((source / "Info.plist").read_bytes())
    target = subprocess.check_output([ROOT / "scripts/go.sh", "env", "GOARCH"], text=True).strip()
    info.update(
        CFBundleIdentifier=IDENTIFIER,
        CFBundleName="xggit QA",
        CFBundleDisplayName="xggit QA",
        CFBundleVersion=str(number),
        CFBundleShortVersionString=version.split("-")[0],
        XGGitVersion=version,
        XGGitTarget=f"darwin-{target}",
        XGGitChannel="test",
        XGGitStateDirectory=str(state),
        XGGitUpdateFeed="",
        XGGitUpdateKey="",
    )
    (contents / "Info.plist").write_bytes(plistlib.dumps(info))
    values = {
        "Version": version,
        "Build": str(number),
        "Channel": "test",
        "Identifier": IDENTIFIER,
        "FixedStateDirectory": str(state),
    }
    flags = [f"-X=xggit/internal/buildinfo.{key}={value}" for key, value in values.items()]
    flags.append("-X=github.com/egoist/mygo.production=1")
    for binary, package in (("xggit", "."), ("xggitctl", "./cmd/xggitctl")):
        subprocess.run(
            [ROOT / "scripts/go.sh", "build", "-trimpath", "-tags", "mygo_noinspector",
             "-ldflags", shlex.join(flags), "-o", contents / "MacOS" / binary, package],
            cwd=ROOT, check=True,
        )
    signature = os.environ.get("XGGIT_CODESIGN_IDENTITY", "-")
    for path, identity in ((contents / "MacOS/xggitctl", f"{IDENTIFIER}.ctl"), (bundle, IDENTIFIER)):
        subprocess.run(["codesign", "--force", "--sign", signature, "--identifier", identity, path], check=True)
    subprocess.run(["codesign", "--verify", "--deep", "--strict", bundle], check=True)


def install(bundle, destination):
    if not destination.exists():
        bundle.rename(destination)
        return
    # macOS atomically exchanges the signed candidate and the previous bundle.
    rename = ctypes.CDLL(None, use_errno=True).renamex_np
    rename.argtypes = (ctypes.c_char_p, ctypes.c_char_p, ctypes.c_uint)
    rename.restype = ctypes.c_int
    rename_swap = 0x00000002
    if rename(os.fsencode(bundle), os.fsencode(destination), rename_swap) != 0:
        err = ctypes.get_errno()
        raise OSError(err, os.strerror(err), destination)


def main():
    if sys.platform != "darwin":
        raise SystemExit("The QA bundle requires macOS")
    build = ROOT / "build"
    cache = ROOT / ".cache"
    state = cache / "xggit-qa-state"
    workspace = state / "workspace"
    source = build / "xggit.app/Contents"
    destination = build / "xggit-qa.app"
    if not (source / "Resources").is_dir():
        raise SystemExit("Build the base macOS resources first with scripts/build-macos.sh")
    for path in (build, cache, state, workspace):
        ensure_directory(path)
    with exclusive_lock(build / ".xggit-qa-build.lock", "The QA bundle is already being built"):
        if destination.is_symlink():
            raise SystemExit(f"Refusing to replace a linked QA bundle: {destination}")
        if destination.exists():
            info = plistlib.loads((destination / "Contents/Info.plist").read_bytes())
            if info["CFBundleIdentifier"] != IDENTIFIER:
                raise SystemExit(f"Refusing to replace an unrelated app: {destination}")
        else:
            info = plistlib.loads((source / "Info.plist").read_bytes())
        number = int(info["CFBundleVersion"]) + 1
        with tempfile.TemporaryDirectory(prefix=".xggit-qa-build-", dir=build) as directory:
            candidate = Path(directory) / destination.name
            build_bundle(source, candidate, state, number)
            with exclusive_lock(workspace / "session.lock", "Quit xggit QA before replacing its bundle"):
                install(candidate, destination)
    print(json.dumps({"bundle": str(destination), "identifier": IDENTIFIER, "build": number, "stateDirectory": str(state)}))


if __name__ == "__main__":
    main()
