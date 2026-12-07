#!/usr/bin/env python3
"""Restore the legacy collaboration snapshot after the retained app rollback."""

import argparse
from contextlib import ExitStack
import fcntl
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import stat
import sys
import tempfile


MAX_LEGACY_BYTES = 32 << 20
INDEX = Path("collaboration.json")
NUMBERS = (Path("collaboration-instance.json"), Path("collaboration-public-numbers.json"))
LOCKS = ("updates/run.lock", "workspace/session.lock", "catalog.lock",
         "collaboration.lock", "operations/.writer.lock")
LEGACY_MAPS = ("Todos", "Threads", "Comments", "Drafts", "Grants", "Receipts")


def read_file(path, limit=None):
    if not stat.S_ISREG(path.lstat().st_mode):
        raise ValueError(f"expected a regular file: {path}")
    with path.open("rb") as stream:
        data = stream.read() if limit is None else stream.read(limit + 1)
    if limit is not None and len(data) > limit:
        raise ValueError(f"file exceeds the legacy reader limit: {path}")
    return data


def read_object(data):
    value = json.loads(data)
    if not isinstance(value, dict):
        raise ValueError("expected a JSON object")
    return value


def real_directory(path):
    if not stat.S_ISDIR(path.lstat().st_mode):
        raise ValueError(f"expected a state directory: {path}")
    return path


def sha256(data):
    return hashlib.sha256(data).hexdigest()


def sync_dir(path):
    fd = os.open(path, os.O_RDONLY | os.O_DIRECTORY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def write_file(path, data):
    with os.fdopen(os.open(path, os.O_CREAT | os.O_EXCL | os.O_WRONLY, 0o600), "wb") as stream:
        stream.write(data)
        stream.flush()
        os.fsync(stream.fileno())


def v3_files(directory):
    index = read_file(directory / INDEX, MAX_LEGACY_BYTES)
    manifest = read_object(index)
    shards = manifest.get("Shards")
    if manifest.get("Version") != 3 or not isinstance(shards, dict) or not shards:
        raise ValueError("expected a v3 collaboration shard manifest")
    real_directory(directory / "collaboration")
    yield INDEX, index
    checkpoint, ledger = [read_file(directory / name) for name in NUMBERS]
    saved, current = read_object(checkpoint), read_object(ledger)
    if not saved.get("instanceId") or any(
        key not in saved or saved[key] != current.get(key)
        for key in ("instanceId", "highWater", "digest")
    ):
        raise ValueError("the public number checkpoint and ledger must agree")
    yield NUMBERS[0], checkpoint
    yield NUMBERS[1], ledger
    visited = set()
    for digest in shards.values():
        if not isinstance(digest, str) or not re.fullmatch(r"[a-f0-9]{64}", digest):
            raise ValueError("invalid collaboration shard digest")
        if digest in visited:
            continue
        visited.add(digest)
        name = Path("collaboration") / f"{digest}.json"
        content = read_file(directory / name, MAX_LEGACY_BYTES)
        if sha256(content) != digest:
            raise ValueError(f"corrupt collaboration shard: {name}")
        yield name, content


def archive_v3(state, archive, backup_digest):
    receipt = archive / "sha256.json"
    metadata = {"legacyBackup": backup_digest, "files": {}}
    if os.path.lexists(archive):
        real_directory(archive)
        metadata["files"] = {str(name): sha256(data) for name, data in v3_files(archive)}
        if read_object(read_file(receipt)) != metadata:
            raise ValueError("retained v3 archive or legacy backup has changed")
        return metadata["files"]

    temporary = Path(tempfile.mkdtemp(prefix=".post-upgrade-", dir=archive.parent))
    try:
        (temporary / "collaboration").mkdir(mode=0o700)
        for name, data in v3_files(state):
            write_file(temporary / name, data)
            metadata["files"][str(name)] = sha256(data)
        write_file(temporary / receipt.name, json.dumps(metadata, sort_keys=True).encode())
        sync_dir(temporary / "collaboration")
        sync_dir(temporary)
        temporary.rename(archive)
        sync_dir(archive.parent)
        return metadata["files"]
    finally:
        if temporary.exists():
            shutil.rmtree(temporary)


def restore(state, transaction_id):
    if not re.fullmatch(r"[a-f0-9]{32}", transaction_id):
        raise ValueError("invalid update transaction ID")
    state = real_directory(state.resolve(strict=True))
    updates = real_directory(state / "updates")
    real_directory(state / "workspace")
    real_directory(state / "operations")
    transactions = real_directory(updates / "transactions")
    with ExitStack() as stack:
        for name in LOCKS:
            fd = os.open(state / name, os.O_RDONLY | os.O_NOFOLLOW)
            handle = stack.enter_context(os.fdopen(fd, "rb"))
            try:
                fcntl.flock(handle, fcntl.LOCK_EX | fcntl.LOCK_NB)
            except BlockingIOError as error:
                raise ValueError(f"quit xggit and wait for the state lock: {name}") from error
        journal = read_object(read_file(updates / "transaction.json", 32 << 10))
        if (journal.get("ID"), journal.get("Schema"), journal.get("Phase")) != (
            transaction_id, 1, "recovered"
        ):
            raise ValueError("run the retained app recovery for this transaction first")
        transaction = real_directory(transactions / transaction_id)
        backup = read_file(transaction / "collaboration-backup.json", MAX_LEGACY_BYTES)
        legacy = read_object(backup)
        if legacy.get("Version") != 1 or any(
            not isinstance(legacy.get(name), dict) for name in LEGACY_MAPS
        ):
            raise ValueError("the retained collaboration backup is incompatible with 318")

        current = read_file(state / INDEX, MAX_LEGACY_BYTES)
        archive = transaction / "post-upgrade-collaboration"
        if current == backup and os.path.lexists(archive):
            archive_v3(state, archive, sha256(backup))
            sync_dir(state)
            return "already restored", archive
        manifest = read_object(current)
        if manifest.get("Version") != 3:
            raise ValueError("expected a v3 collaboration index; existing state was kept")
        if (type(legacy.get("Revision")) is not int or type(manifest.get("Revision")) is not int
                or not 0 <= legacy["Revision"] <= manifest["Revision"]):
            raise ValueError("invalid collaboration backup revision")
        retained = archive_v3(state, archive, sha256(backup))
        if {str(name): sha256(data) for name, data in v3_files(state)} != retained:
            raise ValueError("the v3 state differs from the retained archive")
        sync_dir(transaction)
        # Put the replacement on the same volume and publish the index last.
        with tempfile.TemporaryDirectory(prefix=".legacy-collaboration-", dir=state) as staging:
            replacement = Path(staging) / INDEX
            write_file(replacement, backup)
            os.replace(replacement, state / INDEX)
            sync_dir(state)
        return "restored", archive


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--state-dir", required=True, type=Path)
    parser.add_argument("--transaction", required=True)
    args = parser.parse_args()
    try:
        status, archive = restore(args.state_dir, args.transaction)
    except (OSError, ValueError) as error:
        sys.exit(str(error))
    print(json.dumps({"status": status, "archive": str(archive)}))


if __name__ == "__main__":
    main()
