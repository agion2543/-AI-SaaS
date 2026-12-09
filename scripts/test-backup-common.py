#!/usr/bin/env python3
import hashlib
import importlib.util
import io
import os
import tarfile
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
spec = importlib.util.spec_from_file_location(
    "common", os.path.join(HERE, "shangqing-backup-common.py"))
common = importlib.util.module_from_spec(spec)
spec.loader.exec_module(common)

SHA = "a" * 64
BATCH = "20261209-031700-abcd1234"


def v2_manifest(**over):
    fields = {
        "format": "shangqing-backup-manifest-v2", "batch_id": BATCH,
        "created_at": "2026-12-09T03:20:00Z", "consistency": "write_paused",
        "pause_started_at": "2026-12-09T03:17:00Z",
        "pause_ended_at": "2026-12-09T03:19:00Z",
        "database_snapshot_at": "2026-12-09T03:17:30Z",
        "uploads_archived_at": "2026-12-09T03:18:00Z",
        "database_backup": f"database-{BATCH}.sql.age",
        "database_backup_bytes": "100", "database_backup_sha256": SHA,
        "uploads_backup": f"uploads-{BATCH}.tar.age",
        "uploads_backup_bytes": "50", "uploads_backup_sha256": SHA,
        "schema_ledger_count": "2", "schema_applied_count": "2",
        "schema_non_applied_count": "0", "schema_ledger_digest": SHA,
        "schema_table_inventory_sha256": SHA,
        "schema_trigger_inventory_sha256": SHA, "table_count": "40",
        "uploads_file_count": "1", "uploads_entry_count": "2",
        "uploads_total_bytes": "3", "uploads_inventory_sha256": SHA,
        "retention_days": "14",
    }
    for t in common.KEY_TABLES:
        fields[f"rows_{t}"] = "0"
    for k in common.CROSS_KEYS:
        fields[k] = "0"
    fields.update(over)
    return fields


def write_manifest(dirpath, fields, raw=None):
    path = os.path.join(dirpath, "manifest.txt")
    with open(path, "wb") as fh:
        fh.write(raw if raw is not None else
                 "".join(f"{k}={v}\n" for k, v in fields.items()).encode())
    return path


class ManifestTest(unittest.TestCase):
    def parse(self, fields=None, raw=None):
        with tempfile.TemporaryDirectory() as d:
            path = write_manifest(d, fields or {}, raw)
            parsed = common.parse_kv_file(path)
            return common.validate_manifest(parsed), parsed

    def test_v2_ok(self):
        version, _ = self.parse(v2_manifest())
        self.assertEqual(version, 2)

    def test_v1_ok_but_version1(self):
        fields = {"format": "shangqing-backup-manifest-v1",
                  "created_at": "2026-12-09T03:17:00+08:00",
                  "database_backup": "x.sql.age", "database_backup_bytes": "1",
                  "database_backup_sha256": SHA, "uploads_backup": "u.tar.age",
                  "uploads_backup_bytes": "1", "uploads_backup_sha256": SHA}
        version, _ = self.parse(fields)
        self.assertEqual(version, 1)

    def test_unknown_format_code2(self):
        with self.assertRaises(common.Fail) as ctx:
            self.parse({"format": "nope"})
        self.assertEqual(ctx.exception.code, 2)

    def test_missing_field(self):
        f = v2_manifest(); del f["rows_orders"]
        with self.assertRaises(common.Fail):
            self.parse(f)

    def test_injection_values_rejected(self):
        for bad in ("$(id)", "`id`", "1;id", "'x'", "write_paused;rm"):
            with self.assertRaises(common.Fail, msg=bad):
                self.parse(v2_manifest(consistency=bad))

    def test_duplicate_cr_bom(self):
        for raw in (b"format=x\nformat=y\n", b"format=x\r\n",
                    b"\xef\xbb\xbfformat=x\n", b"format=x", b"format =x\n",
                    b"\nformat=x\n"):
            with self.assertRaises(common.Fail, msg=raw):
                self.parse(raw=raw)

    def test_batch_filename_derivation(self):
        with self.assertRaises(common.Fail):
            self.parse(v2_manifest(database_backup="database-other.sql.age"))

    def test_leading_zero_number(self):
        with self.assertRaises(common.Fail):
            self.parse(v2_manifest(table_count="040"))


class UploadsTest(unittest.TestCase):
    def make_tree(self, root):
        os.makedirs(os.path.join(root, "sub", "empty"))
        with open(os.path.join(root, "a.txt"), "wb") as fh:
            fh.write(b"abc")
        with open(os.path.join(root, "sub", "b.bin"), "wb") as fh:
            fh.write(b"\x00\x01")

    def test_tar_dir_extract_three_way(self):
        with tempfile.TemporaryDirectory() as d:
            root = os.path.join(d, "uploads"); os.makedirs(root)
            self.make_tree(root)
            tar = os.path.join(d, "u.tar")
            common.create_uploads_tar(root, tar)
            from_tar = common.inventory_tar(tar)
            from_dir = common.inventory_dir(root)
            extract = os.path.join(d, "extract"); os.makedirs(extract)
            from_extract_tar = common.inventory_tar(tar, extract)
            from_extracted = common.inventory_dir(os.path.join(extract, "uploads"))
            self.assertEqual(from_tar, from_dir)
            self.assertEqual(from_tar, from_extract_tar)
            self.assertEqual(from_tar, from_extracted)
            self.assertEqual(from_tar["uploads_file_count"], "2")
            self.assertEqual(from_tar["uploads_total_bytes"], "5")

    def test_empty_uploads(self):
        with tempfile.TemporaryDirectory() as d:
            root = os.path.join(d, "uploads"); os.makedirs(root)
            tar = os.path.join(d, "u.tar")
            common.create_uploads_tar(root, tar)
            inv = common.inventory_tar(tar)
            self.assertEqual(inv["uploads_file_count"], "0")
            self.assertEqual(inv["uploads_inventory_sha256"],
                             hashlib.sha256(b"shangqing-uploads-inventory-v1\x00").hexdigest())

    def test_empty_uploads_extract_tree(self):
        with tempfile.TemporaryDirectory() as d:
            root = os.path.join(d, "uploads"); os.makedirs(root)
            tar = os.path.join(d, "u.tar")
            common.create_uploads_tar(root, tar)
            extract = os.path.join(d, "extract"); os.makedirs(extract)
            from_tar = common.inventory_tar(tar, extract)
            self.assertTrue(os.path.isdir(os.path.join(extract, "uploads")))
            self.assertEqual(from_tar, common.inventory_dir(os.path.join(extract, "uploads")))

    def test_no_root_and_double_root_rejected(self):
        for members in (
            [("uploads/a", tarfile.REGTYPE, b"x", "")],
            [("uploads", tarfile.DIRTYPE, None, ""), ("uploads", tarfile.DIRTYPE, None, "")],
            [],
        ):
            with tempfile.TemporaryDirectory() as d:
                with self.assertRaises(common.Fail, msg=str(members)):
                    common.inventory_tar(self.craft_tar(d, members))

    def test_compressed_and_limits_rejected(self):
        import gzip
        with tempfile.TemporaryDirectory() as d:
            root = os.path.join(d, "uploads"); os.makedirs(root)
            with open(os.path.join(root, "a.txt"), "wb") as fh:
                fh.write(b"x" * 100)
            tar = os.path.join(d, "u.tar")
            common.create_uploads_tar(root, tar)
            gz = os.path.join(d, "u.tar.gz")
            with open(tar, "rb") as src, gzip.open(gz, "wb") as dst:
                dst.write(src.read())
            with self.assertRaises(common.Fail):
                common.inventory_tar(gz)
            with self.assertRaises(common.Fail):
                common.inventory_tar(tar, max_total_bytes=50)
            with self.assertRaises(common.Fail):
                common.inventory_tar(tar, max_file_bytes=50)
            with self.assertRaises(common.Fail):
                common.inventory_tar(tar, max_entries=1)
            extract = os.path.join(d, "extract"); os.makedirs(extract)
            with self.assertRaises(common.Fail):
                common.inventory_tar(tar, extract, max_total_bytes=50)
            self.assertFalse(os.path.exists(os.path.join(extract, "uploads", "a.txt")))

    def test_one_byte_change_changes_digest(self):
        with tempfile.TemporaryDirectory() as d:
            root = os.path.join(d, "uploads"); os.makedirs(root)
            self.make_tree(root)
            before = common.inventory_dir(root)
            with open(os.path.join(root, "a.txt"), "wb") as fh:
                fh.write(b"abd")
            self.assertNotEqual(before["uploads_inventory_sha256"],
                                common.inventory_dir(root)["uploads_inventory_sha256"])

    def craft_tar(self, d, members):
        tar = os.path.join(d, "bad.tar")
        with tarfile.open(tar, "w") as tf:
            for name, typ, data, link in members:
                info = tarfile.TarInfo(name)
                info.type = typ
                info.linkname = link
                if data is not None:
                    info.size = len(data)
                    tf.addfile(info, io.BytesIO(data))
                else:
                    tf.addfile(info)
        return tar

    def test_malicious_entries_rejected(self):
        cases = [
            [("uploads/../evil", tarfile.REGTYPE, b"x", "")],
            [("/etc/passwd", tarfile.REGTYPE, b"x", "")],
            [("other/x", tarfile.REGTYPE, b"x", "")],
            [("uploads/link", tarfile.SYMTYPE, None, "/etc/passwd")],
            [("uploads/hard", tarfile.LNKTYPE, None, "uploads/a")],
            [("uploads/fifo", tarfile.FIFOTYPE, None, "")],
            [("uploads/a", tarfile.REGTYPE, b"x", ""),
             ("uploads/a", tarfile.REGTYPE, b"y", "")],
            [("uploads/back\\slash", tarfile.REGTYPE, b"x", "")],
        ]
        for members in cases:
            with tempfile.TemporaryDirectory() as d:
                tar = self.craft_tar(d, members)
                with self.assertRaises(common.Fail, msg=str(members)):
                    common.inventory_tar(tar)

    def test_symlink_in_source_rejected(self):
        with tempfile.TemporaryDirectory() as d:
            root = os.path.join(d, "uploads"); os.makedirs(root)
            os.symlink("/etc/passwd", os.path.join(root, "link"))
            with self.assertRaises(common.Fail):
                common.inventory_dir(root)
            with self.assertRaises(common.Fail):
                common.create_uploads_tar(root, os.path.join(d, "u.tar"))


class ExpectationsTest(unittest.TestCase):
    def sample(self, ledger_state="applied", fingerprint=SHA):
        lines = ["__section__\tcounts"]
        for t in common.KEY_TABLES:
            lines.append(f"rows_{t}\t1")
        for k in common.CROSS_KEYS + common.ORPHAN_KEYS:
            lines.append(f"{k}\t0")
        lines += ["__section__\tledger",
                  f"schema-v1\t{SHA}\t{ledger_state}\t{fingerprint}",
                  "__section__\ttables", "merchants\tInnoDB\tutf8mb4_unicode_ci",
                  "__section__\ttriggers", "__section__\tobjects", "0\t0\t0"]
        return "\n".join(lines) + "\n"

    def test_summarize(self):
        out = common.summarize_expectations(self.sample())
        self.assertEqual(out["schema_applied_count"], "1")
        self.assertEqual(out["schema_non_applied_count"], "0")
        self.assertEqual(out["table_count"], "1")
        self.assertTrue(common.SHA_RE.fullmatch(out["schema_ledger_digest"]))

    def test_applying_counted(self):
        out = common.summarize_expectations(self.sample("applying", ""))
        self.assertEqual(out["schema_non_applied_count"], "1")

    def test_applied_without_fingerprint_fails(self):
        with self.assertRaises(common.Fail):
            common.summarize_expectations(self.sample("applied", ""))


class StateTest(unittest.TestCase):
    def test_claim_race_single_winner(self):
        with tempfile.TemporaryDirectory() as d:
            state = os.path.join(d, "s.state"); lock = os.path.join(d, "s.lock")
            nonce = "b" * 32
            class A: pass
            a = A(); a.state = state; a.lock = lock; a.nonce = nonce
            a.set = [f"batch_id={BATCH}", f"nonce={nonce}", "phase=STAGED"]
            self.assertEqual(common.cmd_state_create(a), 0)
            a.from_phase = "STAGED"; a.to_phase = "FAILSAFE_TAKEOVER"; a.set = []
            self.assertEqual(common.cmd_state_transition(a), 0)
            a.to_phase = "COMPLETING"
            self.assertEqual(common.cmd_state_transition(a), 3)
            fields = common.parse_kv_file(state)
            self.assertEqual(fields["phase"], "FAILSAFE_TAKEOVER")

    def test_nonce_mismatch(self):
        with tempfile.TemporaryDirectory() as d:
            state = os.path.join(d, "s.state"); lock = os.path.join(d, "s.lock")
            nonce = "b" * 32
            class A: pass
            a = A(); a.state = state; a.lock = lock; a.nonce = nonce
            a.set = [f"batch_id={BATCH}", f"nonce={nonce}", "phase=ARMED"]
            common.cmd_state_create(a)
            a.nonce = "c" * 32; a.from_phase = "ARMED"
            a.to_phase = "FAILSAFE_TAKEOVER"; a.set = []
            with self.assertRaises(common.Fail):
                common.cmd_state_transition(a)


if __name__ == "__main__":
    unittest.main(verbosity=2)
