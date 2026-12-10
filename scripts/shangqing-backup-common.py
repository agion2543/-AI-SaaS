#!/usr/bin/env python3
"""Shared strict helpers for Shangqing backup / restore-drill scripts.

Single implementation of: manifest v1/v2/v3 non-executing parsing, uploads
inventory aggregation, tar entry validation + safe extraction, expectation
summarisation (schema ledger / table / trigger digests), failsafe state-file
transitions under a state lock, and atomic publish primitives.
Standard library only. Never prints credentials or file contents.
"""
import argparse
import calendar
import fcntl
import hashlib
import os
import re
import shutil
import struct
import sys
import tarfile
import tempfile
import time

KEY_TABLES = [
    "app_schema_migrations", "admin_users", "merchant_plans", "merchants",
    "stores", "store_products", "orders", "order_items", "payment_records",
    "refund_records", "customer_profiles", "users",
]
CROSS_KEYS = [
    "cross_orders_store_merchant", "cross_refunds_merchant_order",
    "cross_refunds_store_order",
]
ORPHAN_KEYS = [
    "orphan_stores_merchant", "orphan_products_store", "orphan_orders_merchant",
    "orphan_orders_store", "orphan_orders_user", "orphan_items_order",
    "orphan_items_product", "orphan_payments_order", "orphan_refunds_order",
    "orphan_refunds_merchant", "orphan_refunds_store",
    "orphan_customers_merchant", "orphan_users_merchant",
]
SHA_RE = re.compile(r"^[0-9a-f]{64}$")
BATCH_RE = re.compile(r"^[A-Za-z0-9][A-Za-z0-9-]{7,63}$")
TS_RE = re.compile(r"^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$")
KEY_RE = re.compile(r"^[a-z][a-z0-9_]*$")
UNKNOWN_VALUE_RE = re.compile(r"^[A-Za-z0-9._:/+-]{1,128}$")

MANIFEST_FORMATS = {
    "shangqing-backup-manifest-v1": 1,
    "shangqing-backup-manifest-v2": 2,
    "shangqing-backup-manifest-v3": 3,
}
KEY_TABLES_VERSION = 1
KEY_TABLES_BY_VERSION = {1: KEY_TABLES}
V3_CONSISTENCY = "single_transaction_hardlink_snapshot"
V3_SNAPSHOT_WINDOW_MAX_SECONDS = 3600
V3_OFF_MACHINE_CUSTODY = (
    "copy_ciphertext_and_manifest_off_machine_record_manifest_sha256_separately")
V3_AGE_IDENTITY = "store_separately_offline_never_with_backup"
# M1 section 2.2 field table, in producer order. rows_*/cross_* expand from
# KEY_TABLES_BY_VERSION[KEY_TABLES_VERSION] / CROSS_KEYS.
MANIFEST_V3_FIELDS = (
    "format", "batch_id", "created_at", "consistency",
    "uploads_snapshot_completed_at", "database_dump_started_at",
    "uploads_archived_at", "snapshot_window_seconds",
    "database_backup", "database_backup_bytes", "database_backup_sha256",
    "uploads_backup", "uploads_backup_bytes", "uploads_backup_sha256",
    "dump_parameters_sha256",
    "schema_ledger_count", "schema_applied_count",
    "schema_non_applied_count", "schema_ledger_digest",
    "schema_table_inventory_sha256", "table_count",
    "schema_trigger_inventory_sha256", "key_tables_version",
    "orphan_total",
    "uploads_file_count", "uploads_entry_count", "uploads_total_bytes",
    "uploads_inventory_sha256", "retention_days",
    "off_machine_custody", "age_identity",
)


class Fail(Exception):
    def __init__(self, msg, code=1):
        super().__init__(msg)
        self.code = code


def _num(value, field, maximum=10**15):
    if not re.fullmatch(r"0|[1-9][0-9]*", value or ""):
        raise Fail(f"manifest field {field} is not a canonical unsigned integer")
    n = int(value)
    if n > maximum:
        raise Fail(f"manifest field {field} exceeds limit")
    return value


def _sha(value, field):
    if not SHA_RE.fullmatch(value or ""):
        raise Fail(f"manifest field {field} is not a sha256 hex digest")
    return value


def parse_kv_file(path, max_bytes=65536, max_line=512):
    """Strict non-executing key=value parser. Returns dict; raises Fail."""
    try:
        with open(path, "rb") as fh:
            raw = fh.read(max_bytes + 1)
    except OSError as exc:
        raise Fail(f"cannot read file: {exc.strerror or exc}")
    if len(raw) > max_bytes:
        raise Fail("file exceeds size limit")
    if raw.startswith(b"\xef\xbb\xbf"):
        raise Fail("BOM not allowed")
    if b"\r" in raw or b"\x00" in raw:
        raise Fail("CR/NUL not allowed")
    if not raw.endswith(b"\n") or not raw:
        raise Fail("file must end with LF")
    try:
        text = raw.decode("ascii")
    except UnicodeDecodeError:
        raise Fail("file must be pure ASCII")
    out = {}
    for line in text[:-1].split("\n"):
        if not line or len(line.encode()) > max_line:
            raise Fail("empty or overlong line")
        if line != line.strip():
            raise Fail("leading/trailing whitespace not allowed")
        if "=" not in line:
            raise Fail("line without '='")
        key, value = line.split("=", 1)
        if not KEY_RE.fullmatch(key):
            raise Fail(f"invalid key: {key!r}")
        if key in out:
            raise Fail(f"duplicate key: {key}")
        if value == "" or value != value.strip():
            raise Fail(f"empty or padded value for {key}")
        out[key] = value
    return out


def _timestamp_epoch(value, field):
    if not TS_RE.fullmatch(value or ""):
        raise Fail(f"{field} is not UTC RFC3339")
    try:
        parts = [int(value[i:j]) for i, j in
                 ((0, 4), (5, 7), (8, 10), (11, 13), (14, 16), (17, 19))]
        # calendar.timegm alone would normalise e.g. Feb 30; validate ranges
        # against the real calendar first.
        import datetime
        datetime.datetime(*parts, tzinfo=datetime.timezone.utc)
    except ValueError:
        raise Fail(f"{field} is not a valid calendar timestamp")
    return calendar.timegm(tuple(parts) + (0, 0, 0))


def _validate_v1(fields):
    required = ["created_at", "database_backup", "database_backup_bytes",
                "database_backup_sha256", "uploads_backup",
                "uploads_backup_bytes", "uploads_backup_sha256"]
    for k in required:
        if k not in fields:
            raise Fail(f"v1 manifest missing {k}")
    _num(fields["database_backup_bytes"], "database_backup_bytes")
    _num(fields["uploads_backup_bytes"], "uploads_backup_bytes")
    _sha(fields["database_backup_sha256"], "database_backup_sha256")
    _sha(fields["uploads_backup_sha256"], "uploads_backup_sha256")
    for k in ("database_backup", "uploads_backup"):
        if not re.fullmatch(r"[A-Za-z0-9][A-Za-z0-9._-]*", fields[k]):
            raise Fail(f"invalid filename in {k}")
    return 1


def _validate_batch_filenames(fields, version):
    batch = fields["batch_id"]
    if not BATCH_RE.fullmatch(batch):
        raise Fail("invalid batch_id")
    if fields["database_backup"] != f"database-{batch}.sql.age":
        raise Fail("database_backup does not derive from batch_id")
    if fields["uploads_backup"] != f"uploads-{batch}.tar.age":
        raise Fail("uploads_backup does not derive from batch_id")


def _validate_schema_counts(fields):
    if int(fields["schema_non_applied_count"]) != 0:
        raise Fail("schema_non_applied_count must be 0")
    if int(fields["schema_ledger_count"]) != int(fields["schema_applied_count"]):
        raise Fail("schema ledger/applied counts differ")
    if int(fields["schema_applied_count"]) <= 0:
        raise Fail("schema_applied_count must be > 0")
    if int(fields["table_count"]) <= 0:
        raise Fail("table_count must be > 0")


def _validate_v2(fields):
    required = [
        "batch_id", "created_at", "consistency", "pause_started_at",
        "pause_ended_at", "database_snapshot_at", "uploads_archived_at",
        "database_backup", "database_backup_bytes", "database_backup_sha256",
        "uploads_backup", "uploads_backup_bytes", "uploads_backup_sha256",
        "schema_ledger_count", "schema_applied_count",
        "schema_non_applied_count", "schema_ledger_digest",
        "schema_table_inventory_sha256", "schema_trigger_inventory_sha256",
        "table_count", "uploads_file_count", "uploads_entry_count",
        "uploads_total_bytes", "uploads_inventory_sha256", "retention_days",
    ] + [f"rows_{t}" for t in KEY_TABLES] + CROSS_KEYS
    for k in required:
        if k not in fields:
            raise Fail(f"v2 manifest missing {k}")
    _validate_batch_filenames(fields, 2)
    if fields["consistency"] != "write_paused":
        raise Fail("consistency must be write_paused")
    for k in ("created_at", "pause_started_at", "pause_ended_at",
              "database_snapshot_at", "uploads_archived_at"):
        if not TS_RE.fullmatch(fields[k]):
            raise Fail(f"{k} is not UTC RFC3339")
    for k in required:
        if k.endswith(("_bytes", "_count", "_days")) or k.startswith(("rows_", "cross_")) or k == "table_count":
            _num(fields[k], k)
    for k in ("database_backup_sha256", "uploads_backup_sha256",
              "schema_ledger_digest", "schema_table_inventory_sha256",
              "schema_trigger_inventory_sha256", "uploads_inventory_sha256"):
        _sha(fields[k], k)
    _validate_schema_counts(fields)
    return 2


def _validate_v3(fields):
    # Unknown keys are rejected outright (M1 2.1): this also rejects the
    # deleted pause_* fields and the pre-M1.1 timestamp names.
    known = _known_keys(3)
    for k in sorted(fields):
        if k not in known:
            raise Fail(f"v3 manifest unknown key: {k}")
    required = [k for k in MANIFEST_V3_FIELDS if k != "format"] + \
        [f"rows_{t}" for t in KEY_TABLES_BY_VERSION[KEY_TABLES_VERSION]] + \
        CROSS_KEYS
    for k in required:
        if k not in fields:
            raise Fail(f"v3 manifest missing {k}")
    _validate_batch_filenames(fields, 3)
    if fields["consistency"] != V3_CONSISTENCY:
        raise Fail(f"consistency must be {V3_CONSISTENCY}")
    epochs = {k: _timestamp_epoch(fields[k], k) for k in (
        "created_at", "uploads_snapshot_completed_at",
        "database_dump_started_at", "uploads_archived_at")}
    if not (epochs["uploads_snapshot_completed_at"]
            <= epochs["database_dump_started_at"]
            <= epochs["uploads_archived_at"]):
        raise Fail("v3 timestamp order must be uploads snapshot <= "
                   "database dump start <= uploads archived")
    if epochs["created_at"] < max(epochs[k] for k in epochs
                                   if k != "created_at"):
        raise Fail("created_at must not precede snapshot/dump/archive times")
    numeric = [k for k in required if k.endswith(
        ("_bytes", "_count", "_days", "_seconds", "_version", "_total"))
        or k.startswith(("rows_", "cross_")) or k == "table_count"]
    for k in numeric:
        _num(fields[k], k)
    window = (epochs["database_dump_started_at"]
              - epochs["uploads_snapshot_completed_at"])
    if int(fields["snapshot_window_seconds"]) != window:
        raise Fail("snapshot_window_seconds does not match timestamps")
    if window > V3_SNAPSHOT_WINDOW_MAX_SECONDS:
        raise Fail("snapshot_window_seconds exceeds 3600")
    for k in ("database_backup_bytes", "uploads_backup_bytes"):
        if int(fields[k]) <= 0:
            raise Fail(f"{k} must be > 0")
    for k in ("database_backup_sha256", "uploads_backup_sha256",
              "dump_parameters_sha256", "schema_ledger_digest",
              "schema_table_inventory_sha256",
              "schema_trigger_inventory_sha256", "uploads_inventory_sha256"):
        _sha(fields[k], k)
    if int(fields["key_tables_version"]) not in KEY_TABLES_BY_VERSION:
        raise Fail("unknown key_tables_version")
    if int(fields["key_tables_version"]) != KEY_TABLES_VERSION:
        raise Fail("key_tables_version does not match rows_ table set")
    _validate_schema_counts(fields)
    if fields["off_machine_custody"] != V3_OFF_MACHINE_CUSTODY:
        raise Fail("off_machine_custody must be the fixed hint text")
    if fields["age_identity"] != V3_AGE_IDENTITY:
        raise Fail("age_identity must be the fixed hint text")
    return 3


def validate_manifest(fields):
    version = MANIFEST_FORMATS.get(fields.get("format", ""))
    if version is None:
        raise Fail("unknown or missing manifest format", code=2)
    if version == 1:
        return _validate_v1(fields)
    if version == 2:
        return _validate_v2(fields)
    return _validate_v3(fields)


def cmd_parse_manifest(args):
    fields = parse_kv_file(args.path)
    version = validate_manifest(fields)
    known = set(fields)
    for key in sorted(fields):
        if key.startswith("rows_") and key not in {f"rows_{t}" for t in KEY_TABLES}:
            raise Fail(f"unknown rows_ key: {key}")
    # Unknown keys: charset-checked then ignored (not emitted).
    emit = {}
    for key, value in fields.items():
        if key in _known_keys(version):
            emit[key] = value
        elif not UNKNOWN_VALUE_RE.fullmatch(value):
            raise Fail(f"unknown key {key} has illegal value charset")
    emit["manifest_version"] = str(version)
    for key in sorted(emit):
        print(f"{key}={emit[key]}")
    return 0


def _known_keys(version):
    base = {"format", "created_at", "database_backup", "database_backup_bytes",
            "database_backup_sha256", "uploads_backup", "uploads_backup_bytes",
            "uploads_backup_sha256", "retention_days", "off_machine_custody",
            "age_identity"}
    if version == 1:
        return base
    if version == 3:
        return set(MANIFEST_V3_FIELDS) | {
            f"rows_{t}" for t in KEY_TABLES_BY_VERSION[KEY_TABLES_VERSION]
        } | set(CROSS_KEYS)
    return base | {
        "batch_id", "consistency", "pause_started_at", "pause_ended_at",
        "database_snapshot_at", "uploads_archived_at", "schema_ledger_count",
        "schema_applied_count", "schema_non_applied_count",
        "schema_ledger_digest", "schema_table_inventory_sha256",
        "schema_trigger_inventory_sha256", "table_count",
        "uploads_file_count", "uploads_entry_count", "uploads_total_bytes",
        "uploads_inventory_sha256",
    } | {f"rows_{t}" for t in KEY_TABLES} | set(CROSS_KEYS)


# ---------- uploads inventory ----------
MAX_PATH_DEPTH = 64
MAX_PATH_BYTES = 1024


def _validate_rel_path(path):
    if not path or path.startswith("/") or "\\" in path:
        raise Fail(f"illegal uploads path: {path!r}")
    if len(path.encode("utf-8", "surrogateescape")) > MAX_PATH_BYTES:
        raise Fail("uploads path exceeds length limit")
    if len(path.split("/")) > MAX_PATH_DEPTH:
        raise Fail("uploads path exceeds depth limit")
    try:
        raw = path.encode("utf-8", "strict")
        raw.decode("utf-8", "strict")
    except (UnicodeEncodeError, UnicodeDecodeError):
        raise Fail("uploads path is not valid UTF-8")
    for ch in path:
        if ord(ch) < 0x20 or ord(ch) == 0x7F:
            raise Fail("uploads path contains control character")
    for seg in path.split("/"):
        if seg in ("", ".", ".."):
            raise Fail(f"illegal uploads path segment in {path!r}")
    return path


def _inventory_digest(entries):
    """entries: dict rel_path -> (is_dir, size, sha256_bytes_or_None)"""
    h = hashlib.sha256()
    h.update(b"shangqing-uploads-inventory-v1\x00")
    file_count = 0
    total = 0
    for path in sorted(entries, key=lambda p: p.encode("utf-8")):
        is_dir, size, digest = entries[path]
        raw = path.encode("utf-8")
        h.update(b"d" if is_dir else b"f")
        h.update(struct.pack(">Q", len(raw)))
        h.update(raw)
        h.update(struct.pack(">Q", 0 if is_dir else size))
        h.update(b"\x00" * 32 if is_dir else digest)
        if not is_dir:
            file_count += 1
            total += size
    return {
        "uploads_file_count": str(file_count),
        "uploads_entry_count": str(len(entries)),
        "uploads_total_bytes": str(total),
        "uploads_inventory_sha256": h.hexdigest(),
    }


def _add_implicit_parents(entries, path, max_entries=None):
    parts = path.split("/")
    for i in range(1, len(parts)):
        parent = "/".join(parts[:i])
        if parent in entries and not entries[parent][0]:
            raise Fail(f"path conflicts file/dir: {parent}")
        if parent not in entries:
            # Implicit parents count toward the entry budget: a deep path
            # must not grow the in-memory inventory past max_entries.
            if max_entries is not None and len(entries) >= max_entries:
                raise Fail("uploads entry count exceeds limit (implicit parents)")
            entries[parent] = (True, 0, None)


def _hash_stream(fh, limit=None):
    h = hashlib.sha256()
    size = 0
    while True:
        chunk = fh.read(1024 * 1024)
        if not chunk:
            break
        size += len(chunk)
        if limit is not None and size > limit:
            raise Fail("uploads entry exceeds expanded size limit")
        h.update(chunk)
    return size, h.digest()


def _ensure_dir_nofollow(base, rel_parts):
    """Create base/rel_parts component-wise, never following symlinks."""
    cur = base
    for part in rel_parts:
        cur = os.path.join(cur, part)
        try:
            os.mkdir(cur, 0o700)
        except FileExistsError:
            pass
        st = os.lstat(cur)
        import stat as statmod
        if statmod.S_ISLNK(st.st_mode) or not statmod.S_ISDIR(st.st_mode):
            raise Fail(f"extract path component is not a plain directory: {part}")
    return cur


def inventory_tar(tar_path, extract_dir=None, max_entries=100000,
                  max_file_bytes=2 * 1024**3, max_total_bytes=10 * 1024**3):
    entries = {}
    root_seen = 0
    total_declared = 0
    entry_seen = 0
    try:
        # Plain tar only: compressed archives are rejected, never expanded.
        tf = tarfile.open(tar_path, "r:")
    except (tarfile.TarError, OSError) as exc:
        raise Fail(f"uploads archive unreadable or compressed: {exc}")
    with tf:
        for member in tf:
            entry_seen += 1
            if entry_seen > max_entries:
                raise Fail("uploads archive entry count exceeds limit")
            if member.pax_headers and any(
                    k.startswith("GNU.sparse") for k in member.pax_headers):
                raise Fail("sparse archive entry rejected")
            if member.type == tarfile.GNUTYPE_SPARSE:
                raise Fail("sparse archive entry rejected")
            name = member.name
            if name.startswith("./"):
                name = name[2:]
            if name in ("uploads", "uploads/"):
                if not member.isdir() or member.size != 0:
                    raise Fail("uploads root entry is not an empty directory entry")
                root_seen += 1
                if root_seen != 1:
                    raise Fail("uploads root entry must appear exactly once")
                if extract_dir:
                    _ensure_dir_nofollow(extract_dir, ["uploads"])
                continue
            if not name.startswith("uploads/"):
                raise Fail(f"archive entry outside uploads/: {name!r}")
            rel = name[len("uploads/"):]
            if member.isdir():
                rel = rel.rstrip("/")
                _validate_rel_path(rel)
                if rel in entries and not entries[rel][0]:
                    raise Fail(f"duplicate/conflicting entry: {rel}")
                if rel in entries and entries[rel][2] == b"explicit":
                    raise Fail(f"duplicate entry: {rel}")
                if member.size != 0:
                    raise Fail(f"directory entry with payload rejected: {rel}")
                _add_implicit_parents(entries, rel, max_entries)
                entries[rel] = (True, 0, b"explicit")
                if extract_dir:
                    _ensure_dir_nofollow(extract_dir, ["uploads"] + rel.split("/"))
                continue
            if member.issym() or member.islnk():
                raise Fail(f"link entry rejected: {rel}")
            if not member.isfile():
                raise Fail(f"special entry rejected: {rel}")
            _validate_rel_path(rel)
            if rel in entries:
                raise Fail(f"duplicate entry: {rel}")
            if member.size < 0 or member.size > max_file_bytes:
                raise Fail(f"uploads entry size exceeds limit: {rel}")
            total_declared += member.size
            if total_declared > max_total_bytes:
                raise Fail("uploads cumulative expanded size exceeds limit")
            fh = tf.extractfile(member)
            if fh is None:
                raise Fail(f"cannot read archive entry: {rel}")
            if extract_dir:
                parent = _ensure_dir_nofollow(
                    extract_dir, ["uploads"] + rel.split("/")[:-1])
                dest = os.path.join(parent, rel.split("/")[-1])
                size, digest = _extract_and_hash(fh, dest, max_file_bytes)
            else:
                size, digest = _hash_stream(fh, max_file_bytes)
            if size != member.size:
                raise Fail(f"archive entry size mismatch: {rel}")
            _add_implicit_parents(entries, rel, max_entries)
            entries[rel] = (False, size, digest)
    if root_seen != 1:
        raise Fail("uploads root entry must appear exactly once")
    # normalise explicit-dir marker
    entries = {k: (v[0], v[1], None if v[0] else v[2]) for k, v in entries.items()}
    return _inventory_digest(entries)


def _extract_and_hash(fh, dest, limit=None):
    # O_EXCL + O_NOFOLLOW: never follow a pre-planted symlink, never overwrite.
    flags = os.O_WRONLY | os.O_CREAT | os.O_EXCL
    if hasattr(os, "O_NOFOLLOW"):
        flags |= os.O_NOFOLLOW
    fd = os.open(dest, flags, 0o600)
    h = hashlib.sha256()
    size = 0
    try:
        while True:
            chunk = fh.read(1024 * 1024)
            if not chunk:
                break
            size += len(chunk)
            if limit is not None and size > limit:
                raise Fail("uploads entry exceeds expanded size limit during extract")
            h.update(chunk)
            view = memoryview(chunk)
            while view:
                written = os.write(fd, view)
                view = view[written:]
    finally:
        os.close(fd)
    return size, h.digest()


def inventory_dir(root, max_entries=100000, max_file_bytes=2 * 1024**3,
                  max_total_bytes=10 * 1024**3):
    """root is the uploads directory itself."""
    if os.path.islink(root) or not os.path.isdir(root):
        raise Fail("uploads root is not a plain directory")
    entries = {}
    totals = {"bytes": 0}

    def walk(dir_path, prefix, depth=0):
        if depth > MAX_PATH_DEPTH:
            raise Fail("uploads tree exceeds depth limit")
        with os.scandir(dir_path) as it:
            children = list(it)
        for child in children:
            try:
                name = child.name.encode("utf-8", "strict").decode("utf-8", "strict")
            except (UnicodeEncodeError, UnicodeDecodeError):
                raise Fail("uploads filename is not valid UTF-8")
            rel = f"{prefix}/{name}" if prefix else name
            _validate_rel_path(rel)
            if len(entries) >= max_entries:
                raise Fail("uploads tree entry count exceeds limit")
            st = child.stat(follow_symlinks=False)
            import stat as statmod
            if statmod.S_ISLNK(st.st_mode):
                raise Fail(f"symlink rejected: {rel}")
            if statmod.S_ISDIR(st.st_mode):
                entries[rel] = (True, 0, None)
                walk(child.path, rel, depth + 1)
            elif statmod.S_ISREG(st.st_mode):
                if st.st_nlink > 1:
                    raise Fail(f"hard link rejected: {rel}")
                if st.st_size > max_file_bytes:
                    raise Fail(f"uploads file size exceeds limit: {rel}")
                totals["bytes"] += st.st_size
                if totals["bytes"] > max_total_bytes:
                    raise Fail("uploads cumulative size exceeds limit")
                with open(child.path, "rb") as fh:
                    size, digest = _hash_stream(fh, max_file_bytes)
                entries[rel] = (False, size, digest)
            else:
                raise Fail(f"special file rejected: {rel}")

    walk(root, "")
    return _inventory_digest(entries)


def create_uploads_tar(root, tar_path):
    """Create tar from uploads root after full validation; entries uploads/..."""
    if os.path.islink(root) or not os.path.isdir(root):
        raise Fail("uploads root is not a plain directory")
    # Validate first (rejects links/special/non-UTF8) before writing anything.
    inventory_dir(root)
    fd = os.open(tar_path, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    try:
        with os.fdopen(fd, "wb") as raw:
            with tarfile.open(fileobj=raw, mode="w", format=tarfile.PAX_FORMAT) as tf:
                def add_dir(rel):
                    info = tarfile.TarInfo("uploads" if not rel else f"uploads/{rel}")
                    info.type = tarfile.DIRTYPE
                    info.mode = 0o700
                    info.mtime = 0
                    info.uid = info.gid = 0
                    info.uname = info.gname = ""
                    tf.addfile(info)

                def walk(dir_path, prefix):
                    with os.scandir(dir_path) as it:
                        children = sorted(it, key=lambda c: c.name.encode("utf-8", "surrogateescape"))
                    for child in children:
                        rel = f"{prefix}/{child.name}" if prefix else child.name
                        if child.is_dir(follow_symlinks=False):
                            add_dir(rel)
                            walk(child.path, rel)
                        else:
                            st = child.stat(follow_symlinks=False)
                            info = tarfile.TarInfo(f"uploads/{rel}")
                            info.size = st.st_size
                            info.mode = 0o600
                            info.mtime = 0
                            info.uid = info.gid = 0
                            info.uname = info.gname = ""
                            with open(child.path, "rb") as fh:
                                tf.addfile(info, fh)

                add_dir("")
                walk(root, "")
            raw.flush()
            os.fsync(raw.fileno())
    except BaseException:
        try:
            os.unlink(tar_path)
        except OSError:
            pass
        raise


def _print_kv(d):
    for k in sorted(d):
        print(f"{k}={d[k]}")


def cmd_inventory_tar(args):
    _print_kv(inventory_tar(args.tar, args.extract_dir, args.max_entries,
                            args.max_file_bytes, args.max_total_bytes))
    return 0


def cmd_inventory_dir(args):
    _print_kv(inventory_dir(args.root, args.max_entries,
                            args.max_file_bytes, args.max_total_bytes))
    return 0


def cmd_snapshot_copy(args):
    """Copy a plain regular file (O_NOFOLLOW|O_NONBLOCK) to a new 600 file
    + fsync. The copy is the only object later hashed/parsed/decrypted
    (TOCTOU). Hard size cap enforced before and during the copy; a FIFO or
    other non-regular source fails immediately instead of blocking."""
    max_bytes = getattr(args, "max_bytes", None)
    if max_bytes is None:
        max_bytes = 16 * 1024**3
    if max_bytes < 0:
        raise Fail("snapshot max-bytes invalid")
    flags = os.O_RDONLY | getattr(os, "O_NONBLOCK", 0)
    if hasattr(os, "O_NOFOLLOW"):
        flags |= os.O_NOFOLLOW
    src_fd = os.open(args.src, flags)
    dst_created = False
    try:
        import stat as statmod
        st = os.fstat(src_fd)
        if not statmod.S_ISREG(st.st_mode):
            raise Fail("snapshot source is not a plain regular file")
        if st.st_size > max_bytes:
            raise Fail("snapshot source exceeds size limit")
        dst_dir = os.path.dirname(os.path.abspath(args.dst))
        try:
            free = shutil.disk_usage(dst_dir).free
        except OSError as exc:
            raise Fail(f"cannot measure snapshot destination space: {exc}")
        if free < st.st_size:
            raise Fail("insufficient space for snapshot copy")
        dst_fd = os.open(args.dst, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
        dst_created = True
        try:
            copied = 0
            while True:
                chunk = os.read(src_fd, 1024 * 1024)
                if not chunk:
                    break
                copied += len(chunk)
                if copied > max_bytes:
                    raise Fail("snapshot source grew past size limit during copy")
                view = memoryview(chunk)
                while view:
                    written = os.write(dst_fd, view)
                    if written <= 0:
                        raise Fail("snapshot copy write made no progress")
                    view = view[written:]
            if copied != st.st_size:
                raise Fail("snapshot source changed size during copy")
            os.fsync(dst_fd)
        finally:
            os.close(dst_fd)
    except BaseException:
        if dst_created:
            try:
                os.unlink(args.dst)
            except OSError:
                pass
        raise
    finally:
        os.close(src_fd)
    _fsync_dir(os.path.dirname(os.path.abspath(args.dst)))
    return 0


def _write_all(fd, data):
    view = memoryview(data)
    while view:
        written = os.write(fd, view)
        if written <= 0:
            raise OSError("write made no progress")
        view = view[written:]


def _read_previous_latest(latest):
    """Return previous latest bytes, or None if absent. Symlink/non-regular
    latest fails closed before anything is written."""
    flags = os.O_RDONLY | getattr(os, "O_NONBLOCK", 0)
    if hasattr(os, "O_NOFOLLOW"):
        flags |= os.O_NOFOLLOW
    try:
        fd = os.open(latest, flags)
    except FileNotFoundError:
        return None
    try:
        import stat as statmod
        st = os.fstat(fd)
        if not statmod.S_ISREG(st.st_mode):
            raise Fail("latest record is not a plain regular file")
        if st.st_size > 65536:
            raise Fail("latest record exceeds size limit")
        chunks = []
        while True:
            chunk = os.read(fd, 65536)
            if not chunk:
                break
            chunks.append(chunk)
        return b"".join(chunks)
    finally:
        os.close(fd)


def _rollback_latest(latest, previous):
    """Best-effort restore of a non-passed latest after a post-replace
    failure. Returns True only if latest is verifiably non-passed on disk.
    A previous record claiming passed is never restored: the failed commit
    must not leave a passed latest behind."""
    if previous and b"result=passed" not in previous:
        content = previous
    else:
        stamp = time.strftime("%Y-%m-%dT%H:%M:%S+00:00", time.gmtime())
        content = (f"{stamp} result=incomplete batch=unknown "
                   "detail=commit_failed_manual_review_required\n").encode("ascii")
    directory = os.path.dirname(os.path.abspath(latest))
    # Attempt 1: atomic replace with the rollback content.
    try:
        fd, tmp = tempfile.mkstemp(dir=directory, prefix=".restore-drill-latest-")
        try:
            os.fchmod(fd, 0o600)
            _write_all(fd, content)
            os.fsync(fd)
            os.close(fd)
            fd = None
            os.replace(tmp, latest)
            tmp = None
            _fsync_dir(directory)
            return True
        finally:
            if fd is not None:
                os.close(fd)
            if tmp:
                try:
                    os.unlink(tmp)
                except OSError:
                    pass
    except OSError:
        pass
    # Attempt 2: in-place overwrite (different failure surface than rename).
    try:
        flags = os.O_WRONLY | os.O_TRUNC
        if hasattr(os, "O_NOFOLLOW"):
            flags |= os.O_NOFOLLOW
        fd = os.open(latest, flags, 0o600)
        try:
            _write_all(fd, content)
            os.fsync(fd)
        finally:
            os.close(fd)
        _fsync_dir(directory)
        return True
    except OSError:
        pass
    # Rollback impossible: leave an explicit marker so no reader trusts
    # latest; manual verification is required. Never pretend success.
    try:
        marker = latest + ".commit-failed"
        fd = os.open(marker, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
        try:
            _write_all(fd, b"latest_untrusted_manual_review_required\n")
            os.fsync(fd)
        finally:
            os.close(fd)
        _fsync_dir(directory)
    except OSError:
        # Marker itself unwritable: removing latest is the last way to
        # avoid a misleading passed record (absent = unavailable).
        try:
            os.unlink(latest)
            _fsync_dir(directory)
            return True
        except OSError:
            pass
    return False


def _commit_latest(latest, line, log=None):
    """Log append (full write + fsync) first, then latest rename, then
    directory fsync. If anything after the rename fails, latest is rolled
    back to a non-passed record (or a commit-failed marker is left) and
    Fail is raised: a nonzero exit never coexists with a fresh passed
    latest that this call produced."""
    directory = os.path.dirname(os.path.abspath(latest))
    previous = _read_previous_latest(latest)
    fd, tmp = tempfile.mkstemp(dir=directory, prefix=".restore-drill-latest-")
    replaced = False
    try:
        os.fchmod(fd, 0o600)
        _write_all(fd, (line + "\n").encode("ascii"))
        os.fsync(fd)
        os.close(fd)
        fd = None
        if log is not None:
            log_flags = os.O_RDWR | os.O_CREAT | os.O_APPEND  # RDWR: pread last byte
            if hasattr(os, "O_NOFOLLOW"):
                log_flags |= os.O_NOFOLLOW
            log_fd = os.open(log, log_flags, 0o600)
            try:
                os.fchmod(log_fd, 0o600)
                prefix = b""
                size = os.fstat(log_fd).st_size
                if size > 0:
                    # Isolate a partial line left by an earlier failed append
                    # so this record starts on its own line.
                    if os.pread(log_fd, 1, size - 1) != b"\n":
                        prefix = b"\n"
                _write_all(log_fd, prefix + (line + "\n").encode("ascii"))
                os.fsync(log_fd)
            finally:
                os.close(log_fd)
            _fsync_dir(os.path.dirname(os.path.abspath(log)))
        os.replace(tmp, latest)
        tmp = None
        replaced = True
        _fsync_dir(directory)
        # Clear any stale commit-failed marker only AFTER the new latest
        # is durable: a crash before this point leaves the marker, and
        # consumers distrust latest (safe direction). Failure to clear
        # falls into the rollback path below.
        try:
            os.unlink(latest + ".commit-failed")
            _fsync_dir(directory)
        except FileNotFoundError:
            pass
    except BaseException:
        if replaced:
            if not _rollback_latest(latest, previous):
                raise Fail("record commit failed after latest replace and "
                           "rollback failed; latest untrusted, manual "
                           "review required", code=5)
            raise Fail("record commit failed after latest replace; "
                       "latest rolled back to non-passed record")
        raise
    finally:
        if fd is not None:
            try:
                os.close(fd)
            except OSError:
                pass
        if tmp:
            try:
                os.unlink(tmp)
            except OSError:
                pass
    return 0


def cmd_commit_record(args):
    return _commit_latest(args.latest, args.line, log=args.log)


def cmd_atomic_record(args):
    return _commit_latest(args.latest, args.line)


def cmd_create_tar(args):
    create_uploads_tar(args.root, args.tar)
    _print_kv(inventory_tar(args.tar))
    return 0


# ---------- dump normalisation (DEFINER / GTID / client commands) ----------
_CLIENT_COMMANDS = {b"SYSTEM", b"SOURCE", b"TEE", b"PAGER", b"EDIT",
                    b"EXIT", b"QUIT", b"CONNECT", b"REHASH", b"STATUS"}
_OBJECT_WORDS = {b"TABLE": "create_table", b"VIEW": "create_view",
                 b"TRIGGER": "create_trigger", b"PROCEDURE": "create_procedure",
                 b"FUNCTION": "create_function", b"EVENT": "create_event"}
# Streaming bounds: tokenisation yields (kind, start, end) spans into the
# single input buffer -- never a token list or per-token text copies -- and
# lookahead is a snapshot/restore of the tokenizer state over a bounded
# number of significant tokens (DEFINER clause / privileged SET prefix), so
# memory is O(input size) for the one buffer plus O(1) state, regardless of
# token density. Output is emitted as coalesced contiguous input ranges.
_TOKEN_BUDGET = 20000000
_SCAN_CHUNK = 1024 * 1024
_SPACE_RE = re.compile(rb"[ \t\r\n]+")
_WORD_RE = re.compile(rb"[0-9A-Za-z_$\x80-\xff]+")
_DIGITS_RE = re.compile(rb"[0-9]*")
_STRING_SPECIAL_RE = {39: re.compile(rb"['\\]"), 34: re.compile(rb'["\\]')}
_PRIVILEGED_PATTERNS = (
    ((b"@", b"MYSQLDUMP_TEMP_LOG_BIN"), "sql_log_bin"),
    ((b"@", b"@", b"GLOBAL", b".", b"GTID_PURGED"), "gtid"),
    ((b"@", b"@", b"SESSION", b".", b"SQL_LOG_BIN"), "sql_log_bin"),
)


def _check_deadline(deadline):
    if deadline is not None and time.monotonic() > deadline:
        raise Fail("dump normalisation time budget exceeded")


def _word_upper(data, start, end, limit):
    """Upper-cased word text only when short enough to be a keyword of
    interest; long words return None without copying them."""
    if end - start > limit:
        return None
    return bytes(data[start:end]).upper()


class _SqlTokenizer:
    """Streaming mysqldump tokenizer over a bytes/bytearray/mmap buffer.

    next() returns (kind, start, end) spans; strings, quoted identifiers
    and plain comments are single verbatim tokens, so rewrites can never
    touch string data or routine bodies' literals. Conditional comments
    /*!NNNNN ... */ yield open/close markers with executable SQL inside.
    State is exactly (pos, cond_depth, token_count), so callers can
    snapshot/restore for bounded lookahead without buffering tokens.
    Long single-token scans (whitespace/word runs, strings, identifiers)
    check the deadline between chunks / periodically / on completion, so
    one giant token cannot bypass the time budget."""

    __slots__ = ("data", "n", "deadline", "pos", "cond_depth", "count")

    def __init__(self, data, deadline=None):
        self.data = data
        self.n = len(data)
        self.deadline = deadline
        self.pos = 0
        self.cond_depth = 0
        self.count = 0

    def snapshot(self):
        return (self.pos, self.cond_depth, self.count)

    def restore(self, snap):
        self.pos, self.cond_depth, self.count = snap

    def _scan_run(self, pattern, i):
        # Chunked run scan: a giant whitespace/word/digit token checks the
        # deadline between chunks instead of scanning unbounded in one go.
        limit = min(self.n, i + _SCAN_CHUNK)
        end = pattern.match(self.data, i, limit).end()
        while end == limit and limit < self.n:
            _check_deadline(self.deadline)
            limit = min(self.n, limit + _SCAN_CHUNK)
            match = pattern.match(self.data, end, limit)
            if match is None:
                break
            end = match.end()
        return end

    def _scan_string(self, i, quote):
        # Next special char (quote or backslash) via one C scan per
        # segment; segments partition the string, so this stays linear
        # even for escape-dense literals.
        pattern = _STRING_SPECIAL_RE[quote]
        data, n = self.data, self.n
        j = i + 1
        steps = 0
        while j <= n:
            match = pattern.search(data, j)
            if match is None:
                break
            k = match.start()
            steps += 1
            if steps % 8192 == 0:
                _check_deadline(self.deadline)
            if data[k] == 92:  # backslash escapes the next byte
                j = k + 2
                continue
            if k + 1 < n and data[k + 1] == quote:  # doubled quote
                j = k + 2
                continue
            return k + 1
        raise Fail("unterminated string literal in dump")

    def _scan_ident(self, i):
        data, n = self.data, self.n
        j = i + 1
        steps = 0
        while j <= n:
            k = data.find(b"`", j)
            if k < 0:
                break
            steps += 1
            if steps % 8192 == 0:
                _check_deadline(self.deadline)
            if k + 1 < n and data[k + 1] == 96:  # doubled backtick
                j = k + 2
                continue
            return k + 1
        raise Fail("unterminated quoted identifier in dump")

    def next(self):
        i, n, data = self.pos, self.n, self.data
        if i >= n:
            if self.cond_depth:
                raise Fail("unterminated conditional comment in dump")
            return None
        if self.count > _TOKEN_BUDGET:
            raise Fail("dump normalisation token budget exceeded")
        self.count += 1
        if self.count % 8192 == 0:
            _check_deadline(self.deadline)
        c = data[i]
        if c in b" \t\r\n":
            kind, end = "space", self._scan_run(_SPACE_RE, i)
        elif c == 45 and i + 1 < n and data[i + 1] == 45 \
                and (i + 2 >= n or data[i + 2] in b" \t\r\n"):
            j = data.find(b"\n", i)
            kind, end = "comment", n if j < 0 else j
        elif c == 35:  # '#'
            j = data.find(b"\n", i)
            kind, end = "comment", n if j < 0 else j
        elif c == 47 and i + 1 < n and data[i + 1] == 42:  # '/*'
            if i + 2 < n and data[i + 2] == 33:  # '/*!NNNNN'
                kind = "cond_open"
                end = i + 3 if i + 3 >= n else self._scan_run(_DIGITS_RE, i + 3)
                self.cond_depth += 1
            else:
                j = data.find(b"*/", i + 2)
                if j < 0:
                    raise Fail("unterminated comment in dump")
                kind, end = "comment", j + 2
        elif c == 42 and self.cond_depth and i + 1 < n and data[i + 1] == 47:
            kind, end = "cond_close", i + 2
            self.cond_depth -= 1
        elif c in (39, 34):  # single / double quote
            kind, end = "string", self._scan_string(i, c)
        elif c == 96:  # backtick
            kind, end = "ident", self._scan_ident(i)
        elif 48 <= c <= 57 or 65 <= c <= 90 or 97 <= c <= 122 \
                or c in (95, 36) or c >= 128:
            kind, end = "word", self._scan_run(_WORD_RE, i)
        else:
            kind, end = "symbol", i + 1
        if end - i > _SCAN_CHUNK:
            # A single giant token (comment/string/run) must not slip past
            # an expired deadline just because it is one token.
            _check_deadline(self.deadline)
        self.pos = end
        return (kind, i, end)


class _ObjectCounter:
    """CREATE-object counter fed token spans one at a time (before and
    after streams run side by side in a single pass; the output is never
    re-tokenised). Only the last six statement words are kept. DEFINER
    clauses are skipped by a finite-state machine and malformed clauses
    fail closed, matching the previous whole-list counting exactly."""

    __slots__ = ("data", "counts", "window", "state")
    # state: 0 normal, 1 DEFINER seen, 2 expect account, 3 expect '@',
    # 4 expect host, 5 after CURRENT_USER, 6 expect ')'

    def __init__(self, data):
        self.data = data
        self.counts = {v: 0 for v in _OBJECT_WORDS.values()}
        self.window = []
        self.state = 0

    def snapshot(self):
        return (dict(self.counts), list(self.window), self.state)

    def restore(self, snap):
        self.counts, self.window, self.state = snap

    def _add_word(self, upper):
        window = self.window
        window.append(upper)
        if len(window) > 6:
            del window[0]
        if upper in _OBJECT_WORDS and b"CREATE" in window:
            # CREATE [TEMPORARY|OR REPLACE] <object>, allowing the
            # conditional-comment split CREATE*/ /*!...*/ TRIGGER.
            prev = [w for w in window[:-1]
                    if w in (b"CREATE", b"TEMPORARY", b"OR", b"REPLACE")]
            if prev and prev[-1] in (b"CREATE", b"TEMPORARY", b"REPLACE"):
                self.counts[_OBJECT_WORDS[upper]] += 1

    def feed(self, kind, start, end, upper=None):
        state = self.state
        if state == 0:
            if kind == "word":
                if upper == b"DEFINER":
                    self.state = 1
                else:
                    self._add_word(upper)
            elif kind == "symbol" and self.data[start] == 59:  # ';'
                self.window.clear()
            return
        if kind in ("space", "comment"):
            return
        if state == 1:  # DEFINER: clause only if followed by '='
            if kind == "symbol" and self.data[start] == 61:
                self.state = 2
                return
            self.state = 0
            self._add_word(b"DEFINER")
            self.feed(kind, start, end, upper)
        elif state == 2:  # expect account
            if kind == "word" and end - start == 12 \
                    and bytes(self.data[start:end]).upper() == b"CURRENT_USER":
                self.state = 5
            elif kind in ("ident", "string", "word"):
                self.state = 3
            else:
                raise Fail("malformed DEFINER account in dump")
        elif state == 3:  # expect '@'
            if kind == "symbol" and self.data[start] == 64:
                self.state = 4
            else:
                raise Fail("malformed DEFINER account in dump (missing @host)")
        elif state == 4:  # expect host
            if kind in ("ident", "string", "word"):
                self.state = 0
            else:
                raise Fail("malformed DEFINER host in dump")
        elif state == 5:  # after CURRENT_USER: optional '()'
            if kind == "symbol" and self.data[start] == 40:
                self.state = 6
            else:
                self.state = 0
                self.feed(kind, start, end, upper)
        else:  # state == 6, expect ')'
            if kind == "symbol" and self.data[start] == 41:
                self.state = 0
            else:
                raise Fail("malformed DEFINER=CURRENT_USER() in dump")

    def finish(self):
        state = self.state
        if state == 1:  # trailing DEFINER without '=' is a plain word
            self.state = 0
            self._add_word(b"DEFINER")
        elif state == 5:  # DEFINER=CURRENT_USER at EOF is complete
            self.state = 0
        elif state == 2:
            raise Fail("malformed DEFINER clause in dump")
        elif state == 3:
            raise Fail("malformed DEFINER account in dump (missing @host)")
        elif state == 4:
            raise Fail("malformed DEFINER host in dump")
        elif state == 6:
            raise Fail("malformed DEFINER=CURRENT_USER() in dump")
        return self.counts


def _next_significant(tokenizer, before, data):
    """Consume tokens (feeding the before-counter) up to and including the
    next significant one; return it, or None at EOF."""
    while True:
        tok = tokenizer.next()
        if tok is None:
            return None
        kind, start, end = tok
        before.feed(kind, start, end,
                    _word_upper(data, start, end, 9) if kind == "word" else None)
        if kind not in ("space", "comment"):
            return tok


def _scan_definer_clause(tokenizer, before, data):
    """DEFINER already consumed and fed to before. If a = user@host (or
    CURRENT_USER) clause follows, consume through its end and return True.
    If no '=' follows, return False with the tokenizer/before-counter left
    advanced past the peeked token -- the caller restores its snapshot, so
    the peeked tokens are then processed normally. Malformed clauses raise
    Fail (never guess)."""
    tok = _next_significant(tokenizer, before, data)
    if tok is None or tok[0] != "symbol" or data[tok[1]] != 61:  # '='
        return False
    tok = _next_significant(tokenizer, before, data)
    if tok is None:
        raise Fail("malformed DEFINER clause in dump")
    kind, start, end = tok
    if kind == "word" and end - start == 12 \
            and bytes(data[start:end]).upper() == b"CURRENT_USER":
        # Optional '()': peek with snapshot so a non-'(' token stays in
        # the main stream (the clause ends right after CURRENT_USER).
        snap = tokenizer.snapshot()
        bsnap = before.snapshot()
        tok = _next_significant(tokenizer, before, data)
        if tok is not None and tok[0] == "symbol" and data[tok[1]] == 40:
            tok = _next_significant(tokenizer, before, data)
            if tok is None or tok[0] != "symbol" or data[tok[1]] != 41:
                raise Fail("malformed DEFINER=CURRENT_USER() in dump")
        else:
            tokenizer.restore(snap)
            before.restore(bsnap)
        return True
    if kind not in ("ident", "string", "word"):
        raise Fail("malformed DEFINER account in dump")
    tok = _next_significant(tokenizer, before, data)
    if tok is None or tok[0] != "symbol" or data[tok[1]] != 64:  # '@'
        raise Fail("malformed DEFINER account in dump (missing @host)")
    tok = _next_significant(tokenizer, before, data)
    if tok is None or tok[0] not in ("ident", "string", "word"):
        raise Fail("malformed DEFINER host in dump")
    return True


def _scan_privileged_set(tokenizer, before, data):
    """Statement-initial SET already consumed and fed to before. Classify
    GTID_PURGED / SQL_LOG_BIN assignments a restricted drill user cannot
    execute, peeking at most five significant tokens. Return the label, or
    None (caller restores its snapshot) when the prefix cannot match."""
    seq = []
    while True:
        tok = _next_significant(tokenizer, before, data)
        if tok is None:
            return None
        kind, start, end = tok
        if kind == "word":
            item = _word_upper(data, start, end, 22)
        elif kind == "symbol" and data[start] in (64, 46):  # '@' '.'
            item = bytes((data[start],))
        else:
            return None
        seq.append(item)
        seq_t = tuple(seq)
        for pattern, label in _PRIVILEGED_PATTERNS:
            if seq_t == pattern:
                return label
        if not any(pattern[:len(seq_t)] == seq_t
                   for pattern, _label in _PRIVILEGED_PATTERNS):
            return None


def _normalize_stream(data, emit, deadline=None):
    """Single-pass normalisation. emit(start, end) receives coalesced
    contiguous input ranges to copy out; emit(None, None) is one synthetic
    space replacing a removed clause/statement (keeps neighbouring tokens
    from merging). Before/after object counts are accumulated in the same
    pass and must match or Fail is raised."""
    _check_deadline(deadline)
    tokenizer = _SqlTokenizer(data, deadline)
    next_token = tokenizer.next
    before = _ObjectCounter(data)
    after = _ObjectCounter(data)
    stats = {"definer_removed": 0, "gtid_statements_removed": 0,
             "sql_log_bin_statements_removed": 0}
    stmt_has_word = stmt_has_create = stmt_has_alter = False
    prev_sig = None
    prev_backslash = False
    pending_start = pending_end = None

    def flush():
        nonlocal pending_start, pending_end
        if pending_start is not None:
            emit(pending_start, pending_end)
            pending_start = pending_end = None

    while True:
        tok = next_token()
        if tok is None:
            break
        kind, start, end = tok
        upper = _word_upper(data, start, end, 9) if kind == "word" else None
        if upper == b"DEFINER":
            snap = tokenizer.snapshot()
            bsnap = before.snapshot()
            before.feed(kind, start, end, upper)
            if _scan_definer_clause(tokenizer, before, data):
                if not stmt_has_create and not stmt_has_alter \
                        and prev_sig != "cond_open":
                    raise Fail("DEFINER clause outside CREATE context; "
                               "refusing to guess")
                flush()
                emit(None, None)
                after.feed("space", start, start)
                stats["definer_removed"] += 1
                prev_sig = "word"
                prev_backslash = False
                continue
            tokenizer.restore(snap)
            before.restore(bsnap)
        elif upper == b"SET" and not stmt_has_word:
            snap = tokenizer.snapshot()
            bsnap = before.snapshot()
            before.feed(kind, start, end, upper)
            privileged = _scan_privileged_set(tokenizer, before, data)
            if privileged:
                cond_rel = 0
                while True:
                    tok = next_token()
                    if tok is None:
                        raise Fail("unterminated privileged SET in dump")
                    kind, start, end = tok
                    before.feed(
                        kind, start, end,
                        _word_upper(data, start, end, 9)
                        if kind == "word" else None)
                    if kind == "cond_open":
                        cond_rel += 1
                    elif kind == "cond_close":
                        cond_rel -= 1
                        if cond_rel < 0:
                            raise Fail("privileged SET spans conditional "
                                       "comment boundary; refusing to guess")
                    elif kind == "symbol" and data[start] == 59:  # ';'
                        break
                if cond_rel:
                    raise Fail("privileged SET spans conditional comment "
                               "boundary; refusing to guess")
                flush()
                emit(None, None)
                after.feed("space", start, start)
                stats["gtid_statements_removed" if privileged == "gtid"
                      else "sql_log_bin_statements_removed"] += 1
                prev_sig = "symbol"
                prev_backslash = False
                continue
            tokenizer.restore(snap)
            before.restore(bsnap)
            # Fall through: kind/start/end/upper still describe the SET
            # token, which is emitted as an ordinary word.
        if kind == "word":
            if not stmt_has_word and upper in _CLIENT_COMMANDS:
                raise Fail("mysql client command in dump rejected: "
                           + upper.decode())
            stmt_has_word = True
            if upper == b"CREATE":
                stmt_has_create = True
            elif upper == b"ALTER":
                stmt_has_alter = True
        elif kind == "symbol":
            byte = data[start]
            if prev_backslash and byte == 33:  # '\!'
                raise Fail("mysql client command in dump rejected: \\!")
            if byte == 59:  # ';'
                stmt_has_word = stmt_has_create = stmt_has_alter = False
        before.feed(kind, start, end, upper)
        if pending_start is not None and start == pending_end:
            pending_end = end
        else:
            flush()
            pending_start, pending_end = start, end
        after.feed(kind, start, end, upper)
        if kind not in ("space", "comment"):
            prev_sig = kind
        prev_backslash = kind == "symbol" and data[start] == 92
    before_counts = before.finish()
    after_counts = after.finish()
    _check_deadline(deadline)
    if before_counts != after_counts:
        raise Fail("dump object counts changed by normalisation: "
                   f"{before_counts} -> {after_counts}")
    flush()
    for key, value in before_counts.items():
        stats[key + "_count"] = value
    return stats


def normalize_dump(data, deadline=None):
    """Strip DEFINER clauses and GTID/SQL_LOG_BIN privileged SETs from a
    private dump copy; reject statement-initial mysql client commands.
    String literals and comments are copied byte-for-byte. Object counts
    must be identical before/after or Fail is raised."""
    view = memoryview(data)
    parts = []

    def emit(start, end):
        # Parts are coalesced ranges (one per removed clause/statement,
        # not one per token); join copies each range exactly once.
        parts.append(b" " if start is None else view[start:end])

    try:
        stats = _normalize_stream(data, emit, deadline)
        return b"".join(parts), stats
    finally:
        for part in parts:
            if isinstance(part, memoryview):
                part.release()
        view.release()


def cmd_normalize_dump(args):
    max_bytes = getattr(args, "max_bytes", None) or 256 * 1024 * 1024
    time_budget = getattr(args, "time_budget_seconds", None) or 600
    if max_bytes <= 0 or time_budget <= 0:
        raise Fail("normalisation budget invalid")
    deadline = time.monotonic() + time_budget
    flags = os.O_RDONLY | getattr(os, "O_NONBLOCK", 0)
    if hasattr(os, "O_NOFOLLOW"):
        flags |= os.O_NOFOLLOW
    fd = os.open(args.src, flags)
    try:
        import stat as statmod
        st = os.fstat(fd)
        if not statmod.S_ISREG(st.st_mode):
            raise Fail("dump source is not a plain regular file")
        if st.st_size > max_bytes:
            raise Fail("dump exceeds normalisation size limit")
        # Single input buffer filled in place (no chunk list + join
        # copies); tokenisation and output streaming add O(1) state, so
        # peak RSS is the input size plus interpreter/buffer overhead.
        buf = bytearray(st.st_size)
        view = memoryview(buf)
        try:
            total = 0
            while total < len(buf):
                chunk_view = view[total:]
                try:
                    read = os.readv(fd, [chunk_view])
                finally:
                    chunk_view.release()
                if read <= 0:
                    raise Fail("dump changed size during read; refusing")
                total += read
            if os.read(fd, 1):
                raise Fail("dump changed size during read; refusing")
        finally:
            view.release()
    finally:
        os.close(fd)
    dst_fd = os.open(args.dst, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    try:
        view = memoryview(buf)
        out_buf = bytearray()

        def emit(start, end):
            if start is None:
                out_buf.extend(b" ")
            elif end - start >= _SCAN_CHUNK:
                # Large contiguous range: write the view directly, no copy.
                if out_buf:
                    _write_all(dst_fd, out_buf)
                    out_buf.clear()
                chunk_view = view[start:end]
                try:
                    _write_all(dst_fd, chunk_view)
                finally:
                    chunk_view.release()
                return
            else:
                chunk_view = view[start:end]
                try:
                    out_buf.extend(chunk_view)
                finally:
                    chunk_view.release()
            if len(out_buf) >= _SCAN_CHUNK:
                _write_all(dst_fd, out_buf)
                out_buf.clear()

        try:
            stats = _normalize_stream(buf, emit, deadline)
            if out_buf:
                _write_all(dst_fd, out_buf)
                out_buf.clear()
            os.fsync(dst_fd)
        finally:
            view.release()
    except BaseException:
        os.close(dst_fd)
        try:
            os.unlink(args.dst)
        except OSError:
            pass
        raise
    os.close(dst_fd)
    _print_kv({k: str(v) for k, v in stats.items()})
    return 0


# ---------- drill grants exact validation ----------
DRILL_PRIVILEGE_UNIVERSE = {
    "SELECT", "INSERT", "UPDATE", "DELETE", "CREATE", "DROP", "ALTER",
    "INDEX", "REFERENCES", "TRIGGER", "CREATE TEMPORARY TABLES",
    "LOCK TABLES", "CREATE VIEW", "SHOW VIEW",
}


def validate_drill_grants(text, db, user, privileges_csv):
    """Exact-set SHOW GRANTS validation: exactly one USAGE line and one
    drill-database line whose privilege set equals the granted set, exact
    grantee, no WITH GRANT OPTION or any other tail. Anything else fails
    closed (real MySQL output format still needs server verification)."""
    if not re.fullmatch(r"saas_restore_drill_[A-Za-z0-9_]+", db or ""):
        raise Fail("drill database name invalid for grants check")
    if not re.fullmatch(r"sq_drill_[0-9a-f]{12}", user or ""):
        raise Fail("drill user name invalid for grants check")
    expected = {p.strip().upper() for p in privileges_csv.split(",") if p.strip()}
    if not expected or not expected <= DRILL_PRIVILEGE_UNIVERSE:
        raise Fail("requested drill privileges outside allowed universe")
    try:
        raw = text.encode("ascii") if isinstance(text, str) else text
        body = raw.decode("ascii")
    except (UnicodeDecodeError, UnicodeEncodeError):
        raise Fail("SHOW GRANTS output is not ASCII")
    lines = [ln.strip() for ln in body.splitlines() if ln.strip()]
    if len(lines) != 2:
        raise Fail(f"SHOW GRANTS must have exactly 2 lines, got {len(lines)}")
    usage_seen = drill_seen = False
    for line in lines:
        m = re.fullmatch(
            r"GRANT (.+) ON (\*\.\*|`" + re.escape(db.replace("_", "\\_")) + r"`\.\*) TO `"
            + re.escape(user) + r"`@`localhost`", line)
        if not m:
            raise Fail("SHOW GRANTS line outside exact expected shape")
        privs = [p.strip().upper() for p in m.group(1).split(",")]
        if len(privs) != len(set(privs)) or any(
                not re.fullmatch(r"[A-Z ]+", p) for p in privs):
            raise Fail("SHOW GRANTS privilege list malformed")
        if m.group(2) == "*.*":
            if privs != ["USAGE"] or usage_seen:
                raise Fail("unexpected global grant line")
            usage_seen = True
        else:
            if set(privs) != expected or drill_seen:
                raise Fail("drill grant set does not exactly match granted set")
            drill_seen = True
    if not (usage_seen and drill_seen):
        raise Fail("SHOW GRANTS missing USAGE or drill-database line")
    return True


def cmd_validate_drill_grants(args):
    # Full read with hard cap: oversize input fails closed, never truncated.
    raw = sys.stdin.buffer.read(65537)
    if len(raw) > 65536:
        raise Fail("SHOW GRANTS output exceeds size limit")
    text = raw
    validate_drill_grants(text, args.db, args.user, args.privileges)
    print("grants=exact")
    return 0


# ---------- expectations ----------
def expectation_sql():
    counts = []
    for t in KEY_TABLES:
        counts.append(f"SELECT 'rows_{t}', COUNT(*) FROM `{t}`")
    cross = [
        ("cross_orders_store_merchant",
         "SELECT COUNT(*) FROM orders o JOIN stores s ON s.id=o.store_id "
         "WHERE o.store_id IS NOT NULL AND o.merchant_id IS NOT NULL AND s.merchant_id<>o.merchant_id"),
        ("cross_refunds_merchant_order",
         "SELECT COUNT(*) FROM refund_records r JOIN orders o ON o.id=r.order_id "
         "WHERE r.order_id IS NOT NULL AND r.merchant_id IS NOT NULL AND o.merchant_id IS NOT NULL AND r.merchant_id<>o.merchant_id"),
        ("cross_refunds_store_order",
         "SELECT COUNT(*) FROM refund_records r JOIN orders o ON o.id=r.order_id "
         "WHERE r.order_id IS NOT NULL AND r.store_id IS NOT NULL AND o.store_id IS NOT NULL AND r.store_id<>o.store_id"),
    ]
    orphans = [
        ("orphan_stores_merchant", "stores s LEFT JOIN merchants m ON m.id=s.merchant_id WHERE s.merchant_id IS NOT NULL AND m.id IS NULL"),
        ("orphan_products_store", "store_products p LEFT JOIN stores s ON s.id=p.store_id WHERE p.store_id IS NOT NULL AND s.id IS NULL"),
        ("orphan_orders_merchant", "orders o LEFT JOIN merchants m ON m.id=o.merchant_id WHERE o.merchant_id IS NOT NULL AND m.id IS NULL"),
        ("orphan_orders_store", "orders o LEFT JOIN stores s ON s.id=o.store_id WHERE o.store_id IS NOT NULL AND s.id IS NULL"),
        ("orphan_orders_user", "orders o LEFT JOIN users u ON u.id=o.user_id WHERE o.user_id IS NOT NULL AND u.id IS NULL"),
        ("orphan_items_order", "order_items i LEFT JOIN orders o ON o.id=i.order_id WHERE i.order_id IS NOT NULL AND o.id IS NULL"),
        ("orphan_items_product", "order_items i LEFT JOIN store_products p ON p.id=i.product_id WHERE i.product_id IS NOT NULL AND p.id IS NULL"),
        ("orphan_payments_order", "payment_records p LEFT JOIN orders o ON o.id=p.order_id WHERE p.order_id IS NOT NULL AND o.id IS NULL"),
        ("orphan_refunds_order", "refund_records r LEFT JOIN orders o ON o.id=r.order_id WHERE r.order_id IS NOT NULL AND o.id IS NULL"),
        ("orphan_refunds_merchant", "refund_records r LEFT JOIN merchants m ON m.id=r.merchant_id WHERE r.merchant_id IS NOT NULL AND m.id IS NULL"),
        ("orphan_refunds_store", "refund_records r LEFT JOIN stores s ON s.id=r.store_id WHERE r.store_id IS NOT NULL AND s.id IS NULL"),
        ("orphan_customers_merchant", "customer_profiles c LEFT JOIN merchants m ON m.id=c.merchant_id WHERE c.merchant_id IS NOT NULL AND m.id IS NULL"),
        ("orphan_users_merchant", "users u LEFT JOIN merchants m ON m.id=u.merchant_id WHERE u.merchant_id IS NOT NULL AND m.id IS NULL"),
    ]
    lines = ["SELECT '__section__','counts'"]
    lines += counts
    lines += [f"SELECT '{k}', ({sql})" for k, sql in cross]
    lines += [f"SELECT '{k}', COUNT(*) FROM {frag}" for k, frag in orphans]
    lines.append("SELECT '__section__','ledger'")
    lines.append("SELECT version, checksum, state, IFNULL(schema_fingerprint,'') "
                 "FROM app_schema_migrations ORDER BY version")
    lines.append("SELECT '__section__','tables'")
    lines.append("SELECT table_name, IFNULL(engine,''), IFNULL(table_collation,'') "
                 "FROM information_schema.tables WHERE table_schema=DATABASE() "
                 "AND table_type='BASE TABLE' ORDER BY table_name")
    lines.append("SELECT '__section__','triggers'")
    lines.append("SELECT trigger_name FROM information_schema.triggers "
                 "WHERE trigger_schema=DATABASE() ORDER BY trigger_name")
    lines.append("SELECT '__section__','objects'")
    lines.append("SELECT (SELECT COUNT(*) FROM information_schema.views WHERE table_schema=DATABASE()),"
                 "(SELECT COUNT(*) FROM information_schema.routines WHERE routine_schema=DATABASE()),"
                 "(SELECT COUNT(*) FROM information_schema.events WHERE event_schema=DATABASE())")
    return ";\n".join(lines) + ";\n"


def _digest_records(domain, records):
    h = hashlib.sha256()
    h.update(domain.encode() + b"\x00")
    for record in records:
        for field in record:
            raw = field.encode("utf-8")
            h.update(struct.pack(">Q", len(raw)))
            h.update(raw)
    return h.hexdigest()


def summarize_expectations(text):
    sections = {"counts": [], "ledger": [], "tables": [], "triggers": [], "objects": []}
    current = None
    for line in text.splitlines():
        if not line:
            continue
        parts = line.split("\t")
        if parts[0] == "__section__":
            current = parts[1]
            if current not in sections:
                raise Fail(f"unknown expectations section {current}")
            continue
        if current is None:
            raise Fail("expectations output before section marker")
        sections[current].append(parts)
    out = {}
    for parts in sections["counts"]:
        if len(parts) != 2 or not re.fullmatch(r"[a-z_]+", parts[0]):
            raise Fail("malformed counts row")
        _num(parts[1], parts[0])
        if parts[0] in out:
            raise Fail("duplicate counts key")
        out[parts[0]] = parts[1]
    for k in [f"rows_{t}" for t in KEY_TABLES] + CROSS_KEYS + ORPHAN_KEYS:
        if k not in out:
            raise Fail(f"missing expectation {k}")
    ledger = sections["ledger"]
    applied = 0
    non_applied = 0
    records = []
    seen_versions = set()
    for parts in ledger:
        if len(parts) != 4:
            raise Fail("malformed ledger row")
        version, checksum, state, fingerprint = parts
        if version in seen_versions:
            raise Fail("duplicate ledger version")
        seen_versions.add(version)
        if not SHA_RE.fullmatch(checksum):
            raise Fail("ledger checksum is not sha256 hex")
        if state == "applied":
            applied += 1
            if not SHA_RE.fullmatch(fingerprint):
                raise Fail("applied ledger fingerprint missing/invalid")
        else:
            non_applied += 1
        records.append([version, checksum, state, fingerprint])
    records.sort(key=lambda r: r[0].encode())
    out["schema_ledger_count"] = str(len(ledger))
    out["schema_applied_count"] = str(applied)
    out["schema_non_applied_count"] = str(non_applied)
    out["schema_ledger_digest"] = _digest_records("shangqing-schema-ledger-v1", records)
    tables = sections["tables"]
    for parts in tables:
        if len(parts) != 3:
            raise Fail("malformed table inventory row")
    tables_sorted = sorted(tables, key=lambda r: r[0].encode())
    out["table_count"] = str(len(tables))
    out["schema_table_inventory_sha256"] = _digest_records(
        "shangqing-schema-table-inventory-v1", tables_sorted)
    triggers = sorted([p[0] for p in sections["triggers"]], key=lambda s: s.encode())
    if len(set(triggers)) != len(triggers):
        raise Fail("duplicate trigger name")
    out["schema_trigger_inventory_sha256"] = _digest_records(
        "shangqing-schema-trigger-inventory-v1", [[t] for t in triggers])
    if len(sections["objects"]) != 1 or len(sections["objects"][0]) != 3:
        raise Fail("malformed objects row")
    views, routines, events = sections["objects"][0]
    out["object_views"] = views
    out["object_routines"] = routines
    out["object_events"] = events
    return out


def cmd_expectation_sql(args):
    sys.stdout.write(expectation_sql())
    return 0


def cmd_summarize(args):
    _print_kv(summarize_expectations(sys.stdin.read()))
    return 0


# ---------- failsafe state file ----------
STATE_PHASES = {"ARMING", "ARMED", "PAUSED", "STAGED", "RESTORING",
                "COMPLETING", "PUBLISHED", "FAILSAFE_TAKEOVER", "FAILED",
                "RECOVERY_FAILED"}
STATE_KEYS = {"batch_id", "nonce", "phase", "orig_app_active",
              "orig_super_read_only", "intent_stop_app",
              "intent_set_read_only", "app_service", "health_url",
              "deadline_epoch", "result", "updated_at", "recovery_done",
              "retry_count", "backup_pid", "backup_starttime",
              "watchdog_count", "watchdog_arm_failed"}


def _fsync_dir(path):
    fd = os.open(path, os.O_RDONLY)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def _atomic_write(path, text, mode=0o600):
    directory = os.path.dirname(os.path.abspath(path))
    fd, tmp = tempfile.mkstemp(dir=directory, prefix=".state-")
    try:
        os.fchmod(fd, mode)
        with os.fdopen(fd, "w", encoding="ascii") as fh:
            fh.write(text)
            fh.flush()
            os.fsync(fh.fileno())
        os.replace(tmp, path)
        _fsync_dir(directory)
    except BaseException:
        try:
            os.unlink(tmp)
        except OSError:
            pass
        raise


def _state_text(fields):
    return "".join(f"{k}={fields[k]}\n" for k in sorted(fields))


def _validate_state(fields):
    for k in fields:
        if k not in STATE_KEYS:
            raise Fail(f"unknown state key {k}")
    for k in ("batch_id", "nonce", "phase"):
        if k not in fields:
            raise Fail(f"state missing {k}")
    if not BATCH_RE.fullmatch(fields["batch_id"]):
        raise Fail("state batch_id invalid")
    if not re.fullmatch(r"[0-9a-f]{32}", fields["nonce"]):
        raise Fail("state nonce invalid")
    if fields["phase"] not in STATE_PHASES:
        raise Fail("state phase invalid")
    for k, v in fields.items():
        if not re.fullmatch(r"[A-Za-z0-9._:/+-]{1,200}", v):
            raise Fail(f"state value charset invalid for {k}")


class _StateLock:
    def __init__(self, lock_path):
        self.lock_path = lock_path
        self.fd = None

    def __enter__(self):
        os.makedirs(os.path.dirname(os.path.abspath(self.lock_path)), mode=0o700, exist_ok=True)
        self.fd = os.open(self.lock_path, os.O_RDWR | os.O_CREAT, 0o600)
        # Bounded wait: a hung holder must not block claim/guard forever.
        # Timeout is Fail code 7 (callers fail closed / consume budget).
        deadline = time.monotonic() + 10
        while True:
            try:
                fcntl.flock(self.fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
                return self
            except BlockingIOError:
                if time.monotonic() >= deadline:
                    os.close(self.fd); self.fd = None
                    raise Fail("state lock wait timed out", code=7)
                time.sleep(0.05)

    def __exit__(self, *exc):
        fcntl.flock(self.fd, fcntl.LOCK_UN)
        os.close(self.fd)
        return False


def _parse_updates(items):
    out = {}
    for item in items or []:
        if "=" not in item:
            raise Fail(f"bad update {item!r}")
        k, v = item.split("=", 1)
        out[k] = v
    return out


NONTERMINAL_PHASES = {"ARMING", "ARMED", "PAUSED", "STAGED", "RESTORING",
                      "COMPLETING", "FAILSAFE_TAKEOVER", "RECOVERY_FAILED"}
ACTIVE_PAUSE_PHASES = {"ARMING", "ARMED", "PAUSED", "STAGED", "RESTORING"}


def _scan_state_dir(state_dir, exclude_path=None):
    """Parse every *.state in state_dir under the caller's state lock.
    Unparseable state fails closed."""
    out = []
    try:
        names = sorted(os.listdir(state_dir))
    except FileNotFoundError:
        return out
    for name in names:
        if not name.endswith(".state"):
            continue
        path = os.path.join(state_dir, name)
        if exclude_path and os.path.abspath(path) == os.path.abspath(exclude_path):
            continue
        fields = parse_kv_file(path)
        _validate_state(fields)
        out.append(fields)
    return out


def cmd_state_create(args):
    fields = _parse_updates(args.set)
    fields.setdefault("phase", "ARMING")
    _validate_state(fields)
    with _StateLock(args.lock):
        if os.path.exists(args.state):
            raise Fail("state file already exists")
        gate_dir = getattr(args, "gate_dir", "")
        if gate_dir:
            # Atomic gate+create: a failsafe helper holding a non-terminal
            # batch and a new backup can never both enter the pause.
            for other in _scan_state_dir(gate_dir, exclude_path=args.state):
                if other["phase"] in NONTERMINAL_PHASES:
                    raise Fail(
                        f"prior non-terminal batch {other['batch_id']} "
                        f"phase={other['phase']} blocks new pause", code=6)
        _atomic_write(args.state, _state_text(fields))
    _print_kv(fields)
    return 0


def cmd_state_increment(args):
    """Atomically increment a numeric state counter under the state lock.
    Exit 5 (marker watchdog_arm_failed=true persisted) when the budget is
    exhausted; exit 3 on phase mismatch; exit 4 on nonce mismatch. The
    count is persisted BEFORE any timer is created, so a timer can never
    exist without consuming budget."""
    if args.key != "watchdog_count":
        raise Fail("state-increment only supports watchdog_count")
    with _StateLock(args.lock):
        fields = parse_kv_file(args.state)
        _validate_state(fields)
        if args.nonce and fields["nonce"] != args.nonce:
            raise Fail("state nonce mismatch", code=4)
        if args.from_phase and fields["phase"] not in args.from_phase.split(","):
            print(f"phase={fields['phase']}")
            return 3
        current_raw = fields.get("watchdog_count", "")
        if not re.fullmatch(r"0|[1-9][0-9]*", current_raw):
            raise Fail("watchdog_count in state is not a canonical integer")
        current = int(current_raw)
        if current >= args.max_value:
            fields["watchdog_arm_failed"] = "true"
            _validate_state(fields)
            _atomic_write(args.state, _state_text(fields))
            print(f"watchdog_count={current}")
            print("watchdog_budget_exhausted=true")
            return 5
        fields["watchdog_count"] = str(current + 1)
        _validate_state(fields)
        _atomic_write(args.state, _state_text(fields))
        print(f"watchdog_count={current + 1}")
        return 0


def cmd_state_guard_recovery(args):
    """Under the state lock: own batch must still be in a takeover phase
    and no other batch may be in an active pause phase. Exit 6 when another
    active batch owns the service state; exit 3 when own phase moved on.
    Combined with gated state-create this makes helper recovery and new
    backup pause mutually exclusive."""
    with _StateLock(args.lock):
        fields = parse_kv_file(args.state)
        _validate_state(fields)
        if args.nonce and fields["nonce"] != args.nonce:
            raise Fail("state nonce mismatch", code=4)
        if fields["phase"] not in ("FAILSAFE_TAKEOVER", "RECOVERY_FAILED"):
            print(f"phase={fields['phase']}")
            return 3
        for other in _scan_state_dir(args.state_dir, exclude_path=args.state):
            if other["phase"] in ACTIVE_PAUSE_PHASES:
                print(f"other_active_batch={other['batch_id']}:{other['phase']}")
                return 6
        print("guard=ok")
        return 0


def cmd_state_read(args):
    with _StateLock(args.lock):
        fields = parse_kv_file(args.state)
        _validate_state(fields)
    _print_kv(fields)
    return 0


def cmd_state_transition(args):
    """Atomically move phase if current phase in --from and nonce matches.
    Exit 3 (no write) when another party already claimed a terminal phase."""
    updates = _parse_updates(args.set)
    with _StateLock(args.lock):
        fields = parse_kv_file(args.state)
        _validate_state(fields)
        if args.nonce and fields["nonce"] != args.nonce:
            raise Fail("state nonce mismatch", code=4)
        if fields["phase"] not in args.from_phase.split(","):
            print(f"phase={fields['phase']}")
            return 3
        fields.update(updates)
        fields["phase"] = args.to_phase
        _validate_state(fields)
        _atomic_write(args.state, _state_text(fields))
    _print_kv(fields)
    return 0


def cmd_state_update(args):
    """Update non-phase fields only while phase in --from (else exit 3)."""
    updates = _parse_updates(args.set)
    if "phase" in updates:
        raise Fail("state-update cannot change phase")
    with _StateLock(args.lock):
        fields = parse_kv_file(args.state)
        _validate_state(fields)
        if args.nonce and fields["nonce"] != args.nonce:
            raise Fail("state nonce mismatch", code=4)
        if args.from_phase and fields["phase"] not in args.from_phase.split(","):
            print(f"phase={fields['phase']}")
            return 3
        fields.update(updates)
        _validate_state(fields)
        _atomic_write(args.state, _state_text(fields))
    _print_kv(fields)
    return 0


# ---------- atomic publish ----------
def cmd_publish_link(args):
    """Hard-link src to dst without replacing; fsync dir. Commit primitive."""
    try:
        os.link(args.src, args.dst)
    except FileExistsError:
        raise Fail(f"publish target already exists: {args.dst}")
    _fsync_dir(os.path.dirname(os.path.abspath(args.dst)))
    return 0


def cmd_replace_link(args):
    """Atomically point dst at src's inode via temp hard link + rename."""
    directory = os.path.dirname(os.path.abspath(args.dst))
    tmp = os.path.join(directory, f".latest-{os.getpid()}-{os.urandom(4).hex()}")
    try:
        os.link(args.src, tmp)
        os.replace(tmp, args.dst)
        _fsync_dir(directory)
    finally:
        try:
            os.unlink(tmp)
        except OSError:
            pass
    return 0


def cmd_fsync(args):
    for path in args.paths:
        if os.path.isdir(path):
            _fsync_dir(path)
        else:
            fd = os.open(path, os.O_RDONLY)
            try:
                os.fsync(fd)
            finally:
                os.close(fd)
    return 0


def main(argv=None):
    parser = argparse.ArgumentParser(prog="shangqing-backup-common")
    sub = parser.add_subparsers(dest="cmd", required=True)
    p = sub.add_parser("parse-manifest"); p.add_argument("path"); p.set_defaults(fn=cmd_parse_manifest)
    p = sub.add_parser("inventory-tar"); p.add_argument("tar"); p.add_argument("--extract-dir")
    p.add_argument("--max-entries", type=int, default=100000)
    p.add_argument("--max-file-bytes", type=int, default=2 * 1024**3)
    p.add_argument("--max-total-bytes", type=int, default=10 * 1024**3)
    p.set_defaults(fn=cmd_inventory_tar)
    p = sub.add_parser("inventory-dir"); p.add_argument("root")
    p.add_argument("--max-entries", type=int, default=100000)
    p.add_argument("--max-file-bytes", type=int, default=2 * 1024**3)
    p.add_argument("--max-total-bytes", type=int, default=10 * 1024**3)
    p.set_defaults(fn=cmd_inventory_dir)
    p = sub.add_parser("snapshot-copy"); p.add_argument("src"); p.add_argument("dst"); p.add_argument("--max-bytes", type=int, default=16 * 1024**3); p.set_defaults(fn=cmd_snapshot_copy)
    p = sub.add_parser("commit-record"); p.add_argument("--latest", required=True); p.add_argument("--log", required=True); p.add_argument("--line", required=True); p.set_defaults(fn=cmd_commit_record)
    p = sub.add_parser("atomic-record"); p.add_argument("--latest", required=True); p.add_argument("--line", required=True); p.set_defaults(fn=cmd_atomic_record)
    p = sub.add_parser("create-uploads-tar"); p.add_argument("root"); p.add_argument("tar"); p.set_defaults(fn=cmd_create_tar)
    p = sub.add_parser("expectation-sql"); p.set_defaults(fn=cmd_expectation_sql)
    p = sub.add_parser("summarize-expectations"); p.set_defaults(fn=cmd_summarize)
    for name, fn in (("state-create", cmd_state_create), ("state-read", cmd_state_read),
                     ("state-transition", cmd_state_transition), ("state-update", cmd_state_update)):
        p = sub.add_parser(name)
        p.add_argument("--state", required=True)
        p.add_argument("--lock", required=True)
        p.add_argument("--nonce", default="")
        p.add_argument("--set", action="append", default=[])
        if name == "state-create":
            p.add_argument("--gate-dir", default="")
        if name == "state-transition":
            p.add_argument("--from", dest="from_phase", required=True)
            p.add_argument("--to", dest="to_phase", required=True)
        if name == "state-update":
            p.add_argument("--from", dest="from_phase", default="")
        p.set_defaults(fn=fn)
    p = sub.add_parser("state-increment"); p.add_argument("--state", required=True)
    p.add_argument("--lock", required=True); p.add_argument("--nonce", default="")
    p.add_argument("--from", dest="from_phase", default="")
    p.add_argument("--key", default="watchdog_count")
    p.add_argument("--max", dest="max_value", type=int, required=True)
    p.set_defaults(fn=cmd_state_increment)
    p = sub.add_parser("state-guard-recovery"); p.add_argument("--state", required=True)
    p.add_argument("--lock", required=True); p.add_argument("--nonce", default="")
    p.add_argument("--state-dir", required=True); p.set_defaults(fn=cmd_state_guard_recovery)
    p = sub.add_parser("publish-link"); p.add_argument("src"); p.add_argument("dst"); p.set_defaults(fn=cmd_publish_link)
    p = sub.add_parser("replace-link"); p.add_argument("src"); p.add_argument("dst"); p.set_defaults(fn=cmd_replace_link)
    p = sub.add_parser("fsync"); p.add_argument("paths", nargs="+"); p.set_defaults(fn=cmd_fsync)
    p = sub.add_parser("normalize-dump"); p.add_argument("src"); p.add_argument("dst"); p.add_argument("--time-budget-seconds", type=float, default=600)
    p.add_argument("--max-bytes", type=int, default=256*1024*1024); p.set_defaults(fn=cmd_normalize_dump)
    p = sub.add_parser("validate-drill-grants"); p.add_argument("--db", required=True)
    p.add_argument("--user", required=True); p.add_argument("--privileges", required=True)
    p.set_defaults(fn=cmd_validate_drill_grants)
    args = parser.parse_args(argv)
    try:
        return args.fn(args)
    except Fail as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return exc.code
    except OSError as exc:
        print(f"ERROR: {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
