#!/usr/bin/env python3
import hashlib
import importlib.util
import io
import os
import subprocess
import sys
import tarfile
import tempfile
import time
import unittest
from unittest import mock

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


def v3_manifest(**over):
    fields = {
        "format": "shangqing-backup-manifest-v3", "batch_id": BATCH,
        "created_at": "2026-12-09T03:20:00Z",
        "consistency": "single_transaction_hardlink_snapshot",
        "uploads_snapshot_completed_at": "2026-12-09T03:17:00Z",
        "database_dump_started_at": "2026-12-09T03:17:30Z",
        "uploads_archived_at": "2026-12-09T03:18:00Z",
        "snapshot_window_seconds": "30",
        "database_backup": f"database-{BATCH}.sql.age",
        "database_backup_bytes": "100", "database_backup_sha256": SHA,
        "uploads_backup": f"uploads-{BATCH}.tar.age",
        "uploads_backup_bytes": "50", "uploads_backup_sha256": SHA,
        "dump_parameters_sha256": SHA,
        "schema_ledger_count": "2", "schema_applied_count": "2",
        "schema_non_applied_count": "0", "schema_ledger_digest": SHA,
        "schema_table_inventory_sha256": SHA, "table_count": "40",
        "schema_trigger_inventory_sha256": SHA, "key_tables_version": "1",
        "orphan_total": "0",
        "uploads_file_count": "1", "uploads_entry_count": "2",
        "uploads_total_bytes": "3", "uploads_inventory_sha256": SHA,
        "retention_days": "14",
        "off_machine_custody": common.V3_OFF_MACHINE_CUSTODY,
        "age_identity": common.V3_AGE_IDENTITY,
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

    def test_v3_ok_and_cli_emits_version3(self):
        version, _ = self.parse(v3_manifest())
        self.assertEqual(version, 3)
        with tempfile.TemporaryDirectory() as d:
            path = write_manifest(d, v3_manifest(orphan_total="7"))
            out = subprocess.run(
                [sys.executable, os.path.join(HERE, "shangqing-backup-common.py"),
                 "parse-manifest", path],
                capture_output=True, text=True)
            self.assertEqual(out.returncode, 0, out.stderr)
            self.assertIn("manifest_version=3", out.stdout.splitlines())
            self.assertIn("orphan_total=7", out.stdout.splitlines())

    def test_v3_unknown_version_code2(self):
        for fmt in ("shangqing-backup-manifest-v4",
                    "shangqing-backup-manifest-v3x"):
            with self.assertRaises(common.Fail) as ctx:
                self.parse(v3_manifest(format=fmt))
            self.assertEqual(ctx.exception.code, 2, fmt)

    def test_v3_unknown_and_legacy_keys_rejected(self):
        for key in ("pause_started_at", "pause_ended_at",
                    "database_snapshot_at", "uploads_snapshot_at",
                    "snapshot_skew_seconds", "future_field",
                    "rows_unknown_table", "cross_unknown"):
            f = v3_manifest(); f[key] = "0"
            with self.assertRaises(common.Fail, msg=key):
                self.parse(f)

    def test_v3_missing_fields_rejected(self):
        for key in ("batch_id", "consistency",
                    "uploads_snapshot_completed_at", "database_dump_started_at",
                    "snapshot_window_seconds", "dump_parameters_sha256",
                    "key_tables_version", "orphan_total", "rows_orders",
                    "cross_orders_store_merchant", "off_machine_custody",
                    "age_identity", "retention_days"):
            f = v3_manifest(); del f[key]
            with self.assertRaises(common.Fail, msg=key):
                self.parse(f)

    def test_v3_consistency_and_hints_exact(self):
        for over in ({"consistency": "write_paused"},
                     {"off_machine_custody": "copy_it"},
                     {"age_identity": "with_backup"}):
            with self.assertRaises(common.Fail, msg=str(over)):
                self.parse(v3_manifest(**over))

    def test_v3_zero_ciphertext_bytes_rejected(self):
        for key in ("database_backup_bytes", "uploads_backup_bytes"):
            with self.assertRaises(common.Fail, msg=key):
                self.parse(v3_manifest(**{key: "0"}))

    def test_v3_window_recomputed_and_capped(self):
        with self.assertRaises(common.Fail):  # mismatch with timestamps
            self.parse(v3_manifest(snapshot_window_seconds="31"))
        with self.assertRaises(common.Fail):  # >3600 lower bound
            self.parse(v3_manifest(
                database_dump_started_at="2026-12-09T04:17:01Z",
                uploads_archived_at="2026-12-09T04:18:00Z",
                created_at="2026-12-09T04:20:00Z",
                snapshot_window_seconds="3601"))
        version, _ = self.parse(v3_manifest(  # exactly 3600 allowed
            database_dump_started_at="2026-12-09T04:17:00Z",
            uploads_archived_at="2026-12-09T04:18:00Z",
            created_at="2026-12-09T04:20:00Z",
            snapshot_window_seconds="3600"))
        self.assertEqual(version, 3)

    def test_v3_timestamp_order_and_calendar(self):
        bad = [
            {"uploads_snapshot_completed_at": "2026-12-09T03:17:31Z",
             "snapshot_window_seconds": "0"},  # snapshot after dump start
            {"uploads_archived_at": "2026-12-09T03:17:29Z"},
            {"created_at": "2026-12-09T03:17:59Z"},
            {"created_at": "2026-02-30T03:20:00Z"},
            {"created_at": "2026-12-09T24:00:00Z"},
            {"created_at": "2026-12-09T03:20:00+08:00"},
        ]
        for over in bad:
            with self.assertRaises(common.Fail, msg=str(over)):
                self.parse(v3_manifest(**over))

    def test_v3_key_tables_version_and_numbers(self):
        for over in ({"key_tables_version": "2"},
                     {"key_tables_version": "01"},
                     {"orphan_total": "-1"},
                     {"orphan_total": "1000000000000001"},
                     {"table_count": "0"},
                     {"schema_non_applied_count": "1"},
                     {"dump_parameters_sha256": "A" * 64}):
            with self.assertRaises(common.Fail, msg=str(over)):
                self.parse(v3_manifest(**over))

    def test_v3_batch_filename_derivation(self):
        with self.assertRaises(common.Fail):
            self.parse(v3_manifest(uploads_backup="uploads-other.tar.age"))
        with self.assertRaises(common.Fail):
            self.parse(v3_manifest(batch_id="short"))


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



class CommitRecordTest(unittest.TestCase):
    def paths(self, d):
        return os.path.join(d, "latest.txt"), os.path.join(d, "drill.log")

    def test_commit_ok_log_and_latest_agree(self):
        with tempfile.TemporaryDirectory() as d:
            latest, log = self.paths(d)
            common._commit_latest(latest, "t result=passed batch=b", log=log)
            self.assertIn("result=passed", open(latest).read())
            self.assertIn("result=passed", open(log).read())

    def test_second_commit_appends_existing_log(self):
        with tempfile.TemporaryDirectory() as d:
            latest, log = self.paths(d)
            common._commit_latest(latest, "t result=passed batch=a", log=log)
            common._commit_latest(latest, "t result=incomplete batch=b", log=log)
            self.assertIn("batch=b", open(latest).read())
            self.assertEqual(len(open(log).read().splitlines()), 2)

    def test_replace_then_dir_fsync_failure_rolls_back(self):
        with tempfile.TemporaryDirectory() as d:
            latest, log = self.paths(d)
            open(latest, "w").write("t result=incomplete batch=unknown detail=running\n")
            real_fsync_dir = common._fsync_dir
            calls = {"n": 0}
            def flaky(path):
                calls["n"] += 1
                # log-dir fsync (1st) ok; post-replace fsync (2nd) fails;
                # rollback fsync (3rd) ok.
                if calls["n"] == 2:
                    raise OSError("injected dir fsync failure")
                return real_fsync_dir(path)
            with mock.patch.object(common, "_fsync_dir", flaky):
                with self.assertRaises(common.Fail):
                    common._commit_latest(latest, "t result=passed batch=b", log=log)
            self.assertNotIn("result=passed", open(latest).read())

    def test_replace_failure_latest_unchanged(self):
        with tempfile.TemporaryDirectory() as d:
            latest, log = self.paths(d)
            open(latest, "w").write("t result=incomplete batch=unknown\n")
            with mock.patch.object(common.os, "replace",
                                   side_effect=OSError("injected replace failure")):
                with self.assertRaises(OSError):
                    common._commit_latest(latest, "t result=passed batch=b", log=log)
            self.assertNotIn("result=passed", open(latest).read())

    def test_log_partial_write_never_advances_latest(self):
        with tempfile.TemporaryDirectory() as d:
            latest, log = self.paths(d)
            open(latest, "w").write("t result=incomplete batch=unknown\n")
            real_write = os.write
            state = {"done": False}
            def partial(fd, data):
                if not state["done"] and len(data) > 4:
                    state["done"] = True
                    return real_write(fd, data[:4])
                raise OSError("injected write failure")
            # First _write_all is the temp latest file; make it succeed by
            # only failing writes to the log fd (opened later, larger fd set
            # is not reliable) -> instead fail every write after the first
            # complete temp write by counting calls.
            calls = {"n": 0}
            def counting(fd, data):
                calls["n"] += 1
                if calls["n"] == 1:
                    return real_write(fd, data)
                if calls["n"] == 2:
                    return real_write(fd, data[:4])
                raise OSError("injected log write failure")
            with mock.patch.object(common.os, "write", counting):
                with self.assertRaises(OSError):
                    common._commit_latest(latest, "t result=passed batch=b", log=log)
            self.assertNotIn("result=passed", open(latest).read())

    def test_log_fsync_failure_latest_unchanged(self):
        with tempfile.TemporaryDirectory() as d:
            latest, log = self.paths(d)
            open(latest, "w").write("t result=incomplete batch=unknown\n")
            real_fsync = os.fsync
            calls = {"n": 0}
            def flaky(fd):
                calls["n"] += 1
                if calls["n"] == 2:  # temp fsync ok, log fsync fails
                    raise OSError("injected log fsync failure")
                return real_fsync(fd)
            with mock.patch.object(common.os, "fsync", flaky):
                with self.assertRaises(OSError):
                    common._commit_latest(latest, "t result=passed batch=b", log=log)
            self.assertNotIn("result=passed", open(latest).read())

    def test_rollback_impossible_leaves_marker_code5(self):
        with tempfile.TemporaryDirectory() as d:
            latest, log = self.paths(d)
            open(latest, "w").write("t result=incomplete batch=unknown\n")
            real_fsync_dir = common._fsync_dir
            calls = {"n": 0}
            def always_fail_after_first(path):
                calls["n"] += 1
                if calls["n"] >= 2:
                    raise OSError("injected persistent dir fsync failure")
                return real_fsync_dir(path)
            with mock.patch.object(common, "_fsync_dir", always_fail_after_first):
                with self.assertRaises(common.Fail) as ctx:
                    common._commit_latest(latest, "t result=passed batch=b", log=log)
            self.assertEqual(ctx.exception.code, 5)
            self.assertTrue(os.path.exists(latest + ".commit-failed"))

    def test_successful_commit_clears_stale_marker(self):
        with tempfile.TemporaryDirectory() as d:
            latest, log = self.paths(d)
            open(latest, "w").write("old result=passed batch=old\n")
            open(latest + ".commit-failed", "w").write("untrusted\n")
            common._commit_latest(latest, "new result=passed batch=new", log=log)
            self.assertFalse(os.path.exists(latest + ".commit-failed"))
            self.assertIn("result=passed", open(latest).read())

    def test_previous_passed_not_restored_on_rollback(self):
        with tempfile.TemporaryDirectory() as d:
            latest, log = self.paths(d)
            open(latest, "w").write("old result=passed batch=old\n")
            real_fsync_dir = common._fsync_dir
            calls = {"n": 0}
            def flaky(path):
                calls["n"] += 1
                if calls["n"] == 2:
                    raise OSError("injected")
                return real_fsync_dir(path)
            with mock.patch.object(common, "_fsync_dir", flaky):
                with self.assertRaises(common.Fail):
                    common._commit_latest(latest, "new result=passed batch=new", log=log)
            self.assertNotIn("result=passed", open(latest).read())


class SnapshotCopyTest(unittest.TestCase):
    class A: pass

    def copy(self, src, dst, max_bytes):
        a = self.A(); a.src = src; a.dst = dst; a.max_bytes = max_bytes
        return common.cmd_snapshot_copy(a)

    def test_fifo_rejected_without_blocking(self):
        with tempfile.TemporaryDirectory() as d:
            fifo = os.path.join(d, "fifo"); os.mkfifo(fifo)
            with self.assertRaises(common.Fail):
                self.copy(fifo, os.path.join(d, "out"), 1024)
            self.assertFalse(os.path.exists(os.path.join(d, "out")))

    def test_oversize_rejected_and_partial_removed(self):
        with tempfile.TemporaryDirectory() as d:
            src = os.path.join(d, "src"); open(src, "wb").write(b"x" * 2048)
            with self.assertRaises(common.Fail):
                self.copy(src, os.path.join(d, "out"), 1024)
            self.assertFalse(os.path.exists(os.path.join(d, "out")))

    def test_exact_size_ok(self):
        with tempfile.TemporaryDirectory() as d:
            src = os.path.join(d, "src"); open(src, "wb").write(b"x" * 1024)
            self.assertEqual(self.copy(src, os.path.join(d, "out"), 1024), 0)
            self.assertEqual(open(os.path.join(d, "out"), "rb").read(), b"x" * 1024)

    def test_symlink_rejected(self):
        with tempfile.TemporaryDirectory() as d:
            src = os.path.join(d, "src"); open(src, "wb").write(b"x")
            link = os.path.join(d, "link"); os.symlink(src, link)
            with self.assertRaises(OSError):
                self.copy(link, os.path.join(d, "out"), 1024)


class InventoryLimitTest(unittest.TestCase):
    def test_deep_path_rejected(self):
        deep = "/".join(["d"] * (common.MAX_PATH_DEPTH + 1)) + "/f.txt"
        with self.assertRaises(common.Fail):
            common._validate_rel_path(deep)

    def test_implicit_parents_count_toward_limit(self):
        entries = {}
        with self.assertRaises(common.Fail):
            common._add_implicit_parents(entries, "a/b/c/d/f.txt", max_entries=2)
        self.assertLessEqual(len(entries), 2)



class NormalizeDumpTest(unittest.TestCase):
    DUMP = (b"SET @MYSQLDUMP_TEMP_LOG_BIN = @@SESSION.SQL_LOG_BIN;\n"
            b"SET @@SESSION.SQL_LOG_BIN= 0;\n"
            b"SET @@GLOBAL.GTID_PURGED=/*!80000 '+'*/ 'uuid:1-5';\n"
            b"CREATE TABLE t (id bigint, note varchar(99));\n"
            b"INSERT INTO t VALUES (1,'DEFINER=`root`@`localhost` system id');\n"
            b"/*!50003 CREATE*/ /*!50017 DEFINER=`root`@`localhost`*/ "
            b"/*!50003 TRIGGER trg BEFORE INSERT ON t FOR EACH ROW SET NEW.id=NEW.id */;;\n"
            b"CREATE DEFINER='app'@'%' PROCEDURE p() BEGIN SELECT 'x;DEFINER=`a`@`b`'; END ;;\n"
            b"/*!50013 DEFINER=`root`@`localhost` SQL SECURITY DEFINER */\n")

    def test_definer_gtid_stripped_strings_preserved(self):
        out, stats = common.normalize_dump(self.DUMP)
        self.assertEqual(stats["definer_removed"], 3)
        self.assertEqual(stats["gtid_statements_removed"], 1)
        self.assertEqual(stats["sql_log_bin_statements_removed"], 2)
        self.assertEqual(stats["create_table_count"], 1)
        self.assertEqual(stats["create_trigger_count"], 1)
        self.assertEqual(stats["create_procedure_count"], 1)
        self.assertIn(b"'DEFINER=`root`@`localhost` system id'", out)
        self.assertIn(b"'x;DEFINER=`a`@`b`'", out)
        self.assertNotIn(b"GTID_PURGED", out)
        self.assertIn(b"SQL SECURITY DEFINER", out)

    def test_client_commands_rejected(self):
        for bad in (b"system id\n", b"\\! id\n", b"source /etc/passwd\n",
                    b"CREATE TABLE t (id int); tee /tmp/x\n",
                    b"pager cat\n", b"CREATE TABLE t (id int);\npager less\n"):
            with self.assertRaises(common.Fail, msg=bad):
                common.normalize_dump(bad)

    def test_definer_outside_create_rejected(self):
        with self.assertRaises(common.Fail):
            common.normalize_dump(b"SELECT DEFINER=`root`@`localhost`;")

    def test_malformed_definer_rejected(self):
        with self.assertRaises(common.Fail):
            common.normalize_dump(b"CREATE DEFINER=root TRIGGER trg BEFORE INSERT ON t FOR EACH ROW SET @x=1;")

    def test_sql_security_definer_kept(self):
        out, stats = common.normalize_dump(
            b"CREATE SQL SECURITY DEFINER VIEW v AS SELECT 1;")
        self.assertEqual(stats["definer_removed"], 0)
        self.assertIn(b"SQL SECURITY DEFINER", out)

    def test_dense_tokens_preserved(self):
        data = b"a;" * 200000
        out, stats = common.normalize_dump(data)
        self.assertEqual(out, data)
        self.assertEqual(stats["definer_removed"], 0)
        self.assertEqual(stats["create_table_count"], 0)

    def test_oversize_single_tokens_preserved(self):
        giant_string = (b"INSERT INTO t VALUES ('" + b"x" * (2 * 1024 * 1024)
                        + b"DEFINER=`root`@`localhost`;system');")
        out, stats = common.normalize_dump(giant_string)
        self.assertEqual(out, giant_string)
        self.assertEqual(stats["definer_removed"], 0)
        giant_word = b"a" * (2 * 1024 * 1024) + b";"
        out, _stats = common.normalize_dump(giant_word)
        self.assertEqual(out, giant_word)

    def test_whitespace_and_empty_input(self):
        for data in (b"", b" ", b" \t\r\n" * 500000):
            out, stats = common.normalize_dump(data)
            self.assertEqual(out, data)
            self.assertEqual(stats["create_table_count"], 0)

    def test_giant_token_time_budget_not_bypassed(self):
        # One giant token must not slip past an expired deadline just
        # because the token count is tiny.
        past = time.monotonic() - 1
        for data in (b" " * (4 * 1024 * 1024),
                     b"a" * (4 * 1024 * 1024) + b";",
                     b"SELECT '" + b"x" * (4 * 1024 * 1024) + b"';"):
            with self.assertRaises(common.Fail):
                common.normalize_dump(data, deadline=past)

    def test_lookahead_over_many_comments(self):
        # Bounded significant-token lookahead: arbitrarily many comments
        # between DEFINER/SET and the deciding token must still resolve.
        comments = b"/*x*/" * 50000
        out, stats = common.normalize_dump(
            b"CREATE DEFINER" + comments
            + b"=`root`@`localhost` TABLE t (id int);")
        self.assertEqual(stats["definer_removed"], 1)
        self.assertEqual(stats["create_table_count"], 1)
        self.assertNotIn(b"root", out)
        out, stats = common.normalize_dump(
            b"SET" + comments
            + b"@@SESSION.SQL_LOG_BIN=0; CREATE TABLE t (id int);")
        self.assertEqual(stats["sql_log_bin_statements_removed"], 1)
        self.assertEqual(stats["create_table_count"], 1)

    def test_privileged_set_removal_does_not_merge_tokens(self):
        out, stats = common.normalize_dump(
            b"-SET @@SESSION.SQL_LOG_BIN=0;-x;")
        self.assertEqual(stats["sql_log_bin_statements_removed"], 1)
        self.assertEqual(out, b"- -x;")

    def test_normalize_cmd_roundtrip_and_partial_dst_removed(self):
        class A:
            pass
        with tempfile.TemporaryDirectory() as d:
            src = os.path.join(d, "in.sql")
            dst = os.path.join(d, "out.sql")
            open(src, "wb").write(self.DUMP)
            a = A(); a.src = src; a.dst = dst
            a.max_bytes = 256 * 1024 * 1024; a.time_budget_seconds = 600
            self.assertEqual(common.cmd_normalize_dump(a), 0)
            out = open(dst, "rb").read()
            self.assertNotIn(b"GTID_PURGED", out)
            self.assertIn(b"CREATE TABLE", out)
            self.assertEqual(os.stat(dst).st_mode & 0o777, 0o600)
            # Rejected dump: no partial destination is left behind.
            open(src, "wb").write(b"CREATE TABLE t (id int); system id\n")
            dst2 = os.path.join(d, "out2.sql")
            a.dst = dst2
            with self.assertRaises(common.Fail):
                common.cmd_normalize_dump(a)
            self.assertFalse(os.path.exists(dst2))

    @unittest.skipUnless(sys.platform.startswith("linux")
                         and hasattr(os, "wait4"),
                         "wait4 child rusage is Linux-specific here")
    def test_normalize_cmd_dense_token_rss_bounded(self):
        # 2MiB of dense 'a;' tokens previously peaked around 345MiB RSS
        # (full token tuple list + re-tokenisation). Streaming must stay
        # far below that. A small intermediate launcher measures the
        # normalize child with wait4: forking directly from this test
        # process would inherit its high-water RSS into the child's
        # ru_maxrss and pollute the measurement.
        launcher = (
            "import os,subprocess,sys,time\n"
            "script,src,dst=sys.argv[1:4]\n"
            "t=time.monotonic()\n"
            "p=subprocess.Popen([sys.executable,script,'normalize-dump',"
            "src,dst],stdout=subprocess.PIPE,stderr=subprocess.STDOUT)\n"
            "out=p.stdout.read()\n"
            "pid,status,ru=os.wait4(p.pid,0)\n"
            "print(os.waitstatus_to_exitcode(status),ru.ru_maxrss,"
            "round(time.monotonic()-t,3))\n"
            "sys.stdout.write(out.decode())\n")
        data = b"a;" * (1024 * 1024)
        with tempfile.TemporaryDirectory() as d:
            src = os.path.join(d, "in.sql")
            dst = os.path.join(d, "out.sql")
            open(src, "wb").write(data)
            proc = subprocess.run(
                [sys.executable, "-c", launcher,
                 os.path.join(HERE, "shangqing-backup-common.py"), src, dst],
                capture_output=True, text=True, timeout=300)
            self.assertEqual(proc.returncode, 0, proc.stdout + proc.stderr)
            rc, maxrss_kib, _elapsed = proc.stdout.splitlines()[0].split()
            self.assertEqual(int(rc), 0, proc.stdout)
            self.assertLess(int(maxrss_kib), 80 * 1024,
                            f"dense-token peak RSS {int(maxrss_kib) // 1024}MiB")
            self.assertEqual(open(dst, "rb").read(), data)


class DrillGrantsTest(unittest.TestCase):
    DB = "saas_restore_drill_20261209_1_2"
    USER = "sq_drill_0123456789ab"
    PRIVS = "SELECT, INSERT, CREATE, TRIGGER"

    def grants(self, privs=None, tail="", usage_tail="", extra=""):
        return (f"GRANT USAGE ON *.* TO `{self.USER}`@`localhost`{usage_tail}\n"
                f"GRANT {privs or self.PRIVS} ON `{self.DB.replace(chr(95), chr(92)+chr(95))}`.* TO "
                f"`{self.USER}`@`localhost`{tail}\n" + extra)

    def test_exact_ok_any_order(self):
        self.assertTrue(common.validate_drill_grants(
            self.grants("TRIGGER, CREATE, INSERT, SELECT"),
            self.DB, self.USER, self.PRIVS))

    def test_extra_privilege_rejected(self):
        for privs in ("SELECT, INSERT, CREATE, TRIGGER, CREATE ROUTINE",
                      "SELECT, INSERT, CREATE, TRIGGER, EVENT",
                      "SELECT, INSERT, CREATE, TRIGGER, EXECUTE",
                      "SELECT, INSERT, CREATE, TRIGGER, FILE",
                      "ALL PRIVILEGES"):
            with self.assertRaises(common.Fail, msg=privs):
                common.validate_drill_grants(
                    self.grants(privs), self.DB, self.USER, self.PRIVS)

    def test_missing_privilege_rejected(self):
        with self.assertRaises(common.Fail):
            common.validate_drill_grants(
                self.grants("SELECT, INSERT, CREATE"), self.DB, self.USER, self.PRIVS)

    def test_grant_option_tail_rejected(self):
        with self.assertRaises(common.Fail):
            common.validate_drill_grants(
                self.grants(tail=" WITH GRANT OPTION"), self.DB, self.USER, self.PRIVS)
        with self.assertRaises(common.Fail):
            common.validate_drill_grants(
                self.grants(usage_tail=" WITH GRANT OPTION"), self.DB, self.USER, self.PRIVS)

    def test_wrong_grantee_and_extra_line_rejected(self):
        bad = self.grants().replace(self.USER, "sq_drill_ffffffffffff")
        with self.assertRaises(common.Fail):
            common.validate_drill_grants(bad, self.DB, self.USER, self.PRIVS)
        with self.assertRaises(common.Fail):
            common.validate_drill_grants(
                self.grants(extra="GRANT SELECT ON `other`.* TO `x`@`localhost`\n"),
                self.DB, self.USER, self.PRIVS)

    def test_unescaped_underscore_scope_rejected(self):
        bad = self.grants().replace("\\_", "_")
        with self.assertRaises(common.Fail):
            common.validate_drill_grants(bad, self.DB, self.USER, self.PRIVS)

    def test_sibling_database_scope_rejected(self):
        sibling = self.DB[:-1] + "x"
        bad = self.grants().replace(
            self.DB.replace("_", "\\_"), sibling.replace("_", "\\_"))
        with self.assertRaises(common.Fail):
            common.validate_drill_grants(bad, self.DB, self.USER, self.PRIVS)

    def test_oversize_grants_input_fails_closed(self):
        import io
        class A: pass
        a = A(); a.db = self.DB; a.user = self.USER; a.privileges = self.PRIVS
        payload = (self.grants() + "GRANT SELECT ON `x`.* TO `y`@`localhost`\n"
                   + " " * 70000).encode()
        old = common.sys.stdin
        class FakeStdin:
            buffer = io.BytesIO(payload)
        common.sys.stdin = FakeStdin()
        try:
            with self.assertRaises(common.Fail):
                common.cmd_validate_drill_grants(a)
        finally:
            common.sys.stdin = old

    def test_normalize_time_budget_exceeded(self):
        import time as _t
        with self.assertRaises(common.Fail):
            common.normalize_dump(b"SELECT 1; " * 20000,
                                  deadline=_t.monotonic() - 1)

    def test_dangerous_requested_privilege_rejected(self):
        with self.assertRaises(common.Fail):
            common.validate_drill_grants(
                self.grants(), self.DB, self.USER, "SELECT, SUPER")



class StateIncrementGateGuardTest(unittest.TestCase):
    def make_state(self, d, batch=BATCH, phase="FAILSAFE_TAKEOVER", count="0"):
        state = os.path.join(d, batch + ".state"); lock = os.path.join(d, "s.lock")
        nonce = "b" * 32
        class A: pass
        a = A(); a.state = state; a.lock = lock; a.nonce = nonce; a.gate_dir = ""
        a.set = [f"batch_id={batch}", f"nonce={nonce}", f"phase={phase}",
                 f"watchdog_count={count}", "watchdog_arm_failed=false"]
        common.cmd_state_create(a)
        return a, state, lock, nonce

    def increment(self, state, lock, nonce, max_value=3):
        class A: pass
        a = A(); a.state = state; a.lock = lock; a.nonce = nonce
        a.from_phase = "FAILSAFE_TAKEOVER,RECOVERY_FAILED"
        a.key = "watchdog_count"; a.max_value = max_value
        return common.cmd_state_increment(a)

    def test_increment_and_budget_marker(self):
        with tempfile.TemporaryDirectory() as d:
            _, state, lock, nonce = self.make_state(d, count="2")
            self.assertEqual(self.increment(state, lock, nonce, 3), 0)
            self.assertEqual(common.parse_kv_file(state)["watchdog_count"], "3")
            self.assertEqual(self.increment(state, lock, nonce, 3), 5)
            fields = common.parse_kv_file(state)
            self.assertEqual(fields["watchdog_count"], "3")
            self.assertEqual(fields["watchdog_arm_failed"], "true")

    def test_increment_phase_mismatch_no_count(self):
        with tempfile.TemporaryDirectory() as d:
            _, state, lock, nonce = self.make_state(d, phase="PAUSED")
            self.assertEqual(self.increment(state, lock, nonce), 3)
            self.assertEqual(common.parse_kv_file(state)["watchdog_count"], "0")

    def test_concurrent_increments_unique(self):
        import multiprocessing as mp
        with tempfile.TemporaryDirectory() as d:
            _, state, lock, nonce = self.make_state(d)
            def worker(q):
                try:
                    q.put(self.increment(state, lock, nonce, 100))
                except Exception as exc:  # noqa
                    q.put(str(exc))
            ctx = mp.get_context("fork")
            q = ctx.Queue()
            procs = [ctx.Process(target=worker, args=(q,)) for _ in range(10)]
            for pr in procs: pr.start()
            results = [q.get() for _ in procs]
            for pr in procs: pr.join()
            self.assertEqual(results, [0] * 10)
            self.assertEqual(common.parse_kv_file(state)["watchdog_count"], "10")

    def test_gated_create_blocks_nonterminal(self):
        with tempfile.TemporaryDirectory() as d:
            self.make_state(d, phase="RECOVERY_FAILED")
            class A: pass
            a = A(); a.lock = os.path.join(d, "s.lock"); a.nonce = "c" * 32
            a.state = os.path.join(d, "20261209-999999-cccc3333.state")
            a.gate_dir = d
            a.set = ["batch_id=20261209-999999-cccc3333",
                     f"nonce={'c' * 32}", "phase=ARMING"]
            with self.assertRaises(common.Fail) as ctx:
                common.cmd_state_create(a)
            self.assertEqual(ctx.exception.code, 6)
            self.assertFalse(os.path.exists(a.state))

    def test_guard_other_active_and_ok(self):
        with tempfile.TemporaryDirectory() as d:
            _, state, lock, nonce = self.make_state(d)
            class A: pass
            a = A(); a.state = state; a.lock = lock; a.nonce = nonce; a.state_dir = d
            self.assertEqual(common.cmd_state_guard_recovery(a), 0)
            self.make_state(d, batch="20261209-020202-bbbb2222", phase="PAUSED")
            self.assertEqual(common.cmd_state_guard_recovery(a), 6)


if __name__ == "__main__":
    unittest.main(verbosity=2)
