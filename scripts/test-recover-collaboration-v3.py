import fcntl
import json
from pathlib import Path
import runpy
import tempfile
import unittest
from unittest.mock import patch


RECOVERY = runpy.run_path(str(Path(__file__).with_name("recover-collaboration-v3.py")))
RESTORE = RECOVERY["restore"]
TRANSACTION = "a" * 32


class RecoveryTest(unittest.TestCase):
    def setUp(self):
        temporary = tempfile.TemporaryDirectory()
        self.addCleanup(temporary.cleanup)
        self.state = Path(temporary.name).resolve()
        self.transaction = self.state / "updates/transactions" / TRANSACTION
        self.transaction.mkdir(parents=True)
        self.archive = self.transaction / "post-upgrade-collaboration"
        for name in RECOVERY["LOCKS"]:
            path = self.state / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.touch()
        self.journal = self.state / "updates/transaction.json"
        self.write(self.journal, {"Schema": 1, "ID": TRANSACTION, "Phase": "recovered"})
        self.legacy = {"Version": 1, "Revision": 8, **{name: {} for name in RECOVERY["LEGACY_MAPS"]}}
        self.backup = self.transaction / "collaboration-backup.json"
        self.write(self.backup, self.legacy)
        self.index = self.state / RECOVERY["INDEX"]
        self.shard = b'{"composite":{"Type":"composite"}}'
        digest = RECOVERY["sha256"](self.shard)
        self.object_path = Path("collaboration") / f"{digest}.json"
        (self.state / "collaboration").mkdir()
        (self.state / self.object_path).write_bytes(self.shard)
        self.manifest = {"Version": 3, "Revision": 9, "Shards": {"todos/0": digest}}
        self.write(self.index, self.manifest)
        checkpoint = {"instanceId": "fixture", "highWater": 2, "digest": "fixture"}
        first, second = RECOVERY["NUMBERS"]
        self.write(self.state / first, checkpoint)
        self.write(self.state / second, {**checkpoint, "numbers": {"todo:old": 1, "todo:new": 2}})

    def write(self, path, data):
        path.write_text(json.dumps(data))

    def test_archives_before_replace_and_can_resume(self):
        with patch("os.replace", side_effect=OSError("simulated failed index replacement")):
            with self.assertRaisesRegex(OSError, "failed index replacement"):
                RESTORE(self.state, TRANSACTION)
        self.assertEqual(self.index.read_bytes(), (self.archive / self.index.name).read_bytes())
        self.assertEqual((self.archive / self.object_path).read_bytes(), self.shard)
        self.assertEqual(RESTORE(self.state, TRANSACTION), ("restored", self.archive))
        self.assertEqual(self.index.read_bytes(), self.backup.read_bytes())
        for name in RECOVERY["NUMBERS"]:
            self.assertEqual((self.archive / name).read_bytes(), (self.state / name).read_bytes())
        self.assertEqual(RESTORE(self.state, TRANSACTION), ("already restored", self.archive))
        self.write(self.index, self.legacy | {"Revision": 9})
        with self.assertRaisesRegex(ValueError, "existing state was kept"):
            RESTORE(self.state, TRANSACTION)
        self.assertEqual(json.loads(self.index.read_text())["Revision"], 9)

    def test_refuses_live_owner_missing_recovery_and_invalid_backup(self):
        with (self.state / "collaboration.lock").open("rb") as handle:
            fcntl.flock(handle, fcntl.LOCK_EX | fcntl.LOCK_NB)
            with self.assertRaisesRegex(ValueError, "state lock"):
                RESTORE(self.state, TRANSACTION)
        self.write(self.journal, {"Schema": 1, "ID": TRANSACTION, "Phase": "installed"})
        with self.assertRaisesRegex(ValueError, "app recovery"):
            RESTORE(self.state, TRANSACTION)
        self.write(self.journal, {"Schema": 1, "ID": TRANSACTION, "Phase": "recovered"})
        self.write(self.backup, self.legacy | {"Version": 3})
        with self.assertRaisesRegex(ValueError, "incompatible"):
            RESTORE(self.state, TRANSACTION)
        self.assertFalse(self.archive.exists())
        self.assertEqual(json.loads(self.index.read_text()), self.manifest)

    def test_refuses_damaged_archive_after_interruption(self):
        with patch("os.replace", side_effect=OSError("simulated failed index replacement")):
            with self.assertRaises(OSError):
                RESTORE(self.state, TRANSACTION)
        (self.archive / self.object_path).write_bytes(b"damaged")
        with self.assertRaisesRegex(ValueError, "corrupt collaboration shard"):
            RESTORE(self.state, TRANSACTION)
        self.assertEqual(json.loads(self.index.read_text()), self.manifest)


if __name__ == "__main__":
    unittest.main()
