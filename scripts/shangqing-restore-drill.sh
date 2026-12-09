#!/usr/bin/env bash
# Isolated restore drill. passed requires: manifest v2 + off-machine anchor,
# ciphertext SHA/size, decrypt, import, schema ledger/table/trigger digests,
# key-table expected rows, orphan=0, cross-tenant counts equal, uploads
# inventory three-way equal, and cleanup verified. No anchor or v1 manifest
# caps at incomplete. Cleanup failure forces failed.
set -uo pipefail
umask 077
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
BACKUP_DIR="${BACKUP_DIR:-/var/backups/shangqing}"
OPS_STATE_DIR="${OPS_STATE_DIR:-/var/lib/shangqing-ops}"
IDENTITY_FILE="${AGE_IDENTITY_FILE:-/root/.config/shangqing/backup-identity.txt}"
COMMON="${SHANGQING_BACKUP_COMMON:-$SCRIPT_DIR/shangqing-backup-common.py}"
PYTHON_BIN="${PYTHON_BIN:-python3}"; MYSQL_BIN="${MYSQL_BIN:-mysql}"
MYSQL_ADMIN_USER="${MYSQL_ADMIN_USER:-root}"; AGE_BIN="${AGE_BIN:-age}"
LOCK_FILE="${BACKUP_RESTORE_LOCK_FILE:-$OPS_STATE_DIR/backup-restore.lock}"
DRILL_LOG="$OPS_STATE_DIR/restore-drill.log"
DRILL_LATEST="$OPS_STATE_DIR/restore-drill-latest.txt"
TMP_BASE="${RESTORE_DRILL_TMP_BASE:-/tmp}"
start_epoch="$(date +%s)"
result="failed"; detail="not_completed"; batch_id="unknown"; anchor_state="missing"
manifest_version="unknown"; cap_incomplete=0; cleanup_failed=0
tmp_dir=""; drill_db=""; db_created=0; record_written=0

usage() { echo "usage: shangqing-restore-drill.sh [--manifest PATH] [--manifest-sha256 HEX]" >&2; }
MANIFEST=""; EXPECTED_ANCHOR=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --manifest) MANIFEST="${2:-}"; shift 2 ;;
    --manifest-sha256) EXPECTED_ANCHOR="${2:-}"; shift 2 ;;
    --*) usage; exit 2 ;;
    *) [[ -z "$MANIFEST" ]] && MANIFEST="$1" || { usage; exit 2; }; shift ;;
  esac
done
[[ -n "$MANIFEST" ]] || MANIFEST="$BACKUP_DIR/backup-manifest-latest.txt"
if [[ -n "$EXPECTED_ANCHOR" && ! "$EXPECTED_ANCHOR" =~ ^[0-9a-f]{64}$ ]]; then
  echo "ERROR: --manifest-sha256 must be 64 lowercase hex" >&2; exit 2
fi
if [[ "${SHANGQING_TEST_MODE:-}" != "1" && "$(id -u)" -ne 0 ]]; then
  echo "shangqing-restore-drill must run as root" >&2; exit 2
fi
command -v "$PYTHON_BIN" >/dev/null || { echo "ERROR: python3 is required" >&2; exit 2; }
for bin in "$AGE_BIN" "$MYSQL_BIN" sha256sum flock df; do
  command -v "$bin" >/dev/null || { echo "ERROR: missing required command: $bin" >&2; exit 2; }
done
[[ -f "$COMMON" ]] || { echo "ERROR: backup common script missing" >&2; exit 2; }
install -d -m 700 "$OPS_STATE_DIR" || exit 2

exec 9>"$LOCK_FILE"
if ! flock -n 9; then
  echo "ERROR: another backup/restore instance holds the lock" >&2
  exit 2
fi
chmod 600 "$LOCK_FILE" 2>/dev/null || true

mysql_admin() { "$MYSQL_BIN" -u "$MYSQL_ADMIN_USER" --batch --skip-column-names "$@" 9>&-; }

atomic_record() { # text
  local tmp="$OPS_STATE_DIR/.restore-drill-latest.$$.$RANDOM.tmp"
  printf '%s\n' "$1" > "$tmp" || return 1
  chmod 600 "$tmp" || { rm -f -- "$tmp"; return 1; }
  mv -f -- "$tmp" "$DRILL_LATEST" || { rm -f -- "$tmp"; return 1; }
  chmod 600 "$DRILL_LATEST" || return 1
}

# Overwrite any old passed before producing plaintext; failure here aborts.
if ! atomic_record "$(date -Is) result=incomplete batch=unknown manifest_anchor=unknown detail=running"; then
  echo "ERROR: cannot overwrite restore-drill latest record; aborting before decrypt" >&2
  exit 2
fi

# Residual scan: report only, never auto-delete unowned resources.
residual=0
for d in "$TMP_BASE"/shangqing-restore-drill.*; do
  [[ -e "$d" ]] || continue
  echo "ALERT residual restore-drill temp resource: $d (manual review, not deleted)" >&2
  residual=1
done
residual_dbs="$(mysql_admin -e "SELECT SCHEMA_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME LIKE 'saas_restore_drill_%';" 2>/dev/null || true)"
if [[ -n "$residual_dbs" ]]; then
  echo "ALERT residual restore-drill databases present (manual review, not deleted)" >&2
  residual=1
fi
[[ $residual -eq 1 ]] && cap_incomplete=1

cleanup_and_record() {
  local rc=$?
  trap - EXIT INT TERM
  # Cleanup with verification; any failure forces failed.
  if [[ $db_created -eq 1 && -n "$drill_db" ]]; then
    if ! mysql_admin -e "DROP DATABASE \`$drill_db\`;" >/dev/null 2>&1; then cleanup_failed=1; fi
    remaining="$(mysql_admin -e "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME='$drill_db';" 2>/dev/null | tr -d '[:space:]')"
    [[ "$remaining" == "0" ]] || cleanup_failed=1
  fi
  if [[ -n "$tmp_dir" ]]; then
    if [[ "$tmp_dir" == "$TMP_BASE"/shangqing-restore-drill.* && -d "$tmp_dir" && ! -L "$tmp_dir" ]]; then
      rm -rf -- "$tmp_dir" 2>/dev/null || cleanup_failed=1
      [[ ! -e "$tmp_dir" ]] || cleanup_failed=1
    else
      cleanup_failed=1
    fi
  fi
  if [[ $cleanup_failed -eq 0 ]]; then detail="${detail} cleanup=verified"; fi
  if [[ $cleanup_failed -eq 1 ]]; then
    result="failed"; detail="${detail} cleanup_failed=yes"
    echo "ALERT restore drill cleanup failed; result forced to failed" >&2
    [[ $rc -eq 0 ]] && rc=1
  fi
  if [[ "$result" == "passed" && $cap_incomplete -eq 1 ]]; then
    result="incomplete"; rc=3
  fi
  local duration=$(( $(date +%s) - start_epoch ))
  local line
  line="$(date -Is) result=$result batch=$batch_id manifest_version=$manifest_version manifest_anchor=$anchor_state duration_seconds=$duration $detail"
  if atomic_record "$line" && printf '%s\n' "$line" >> "$DRILL_LOG" && chmod 600 "$DRILL_LOG"; then
    record_written=1
  else
    echo "ALERT restore drill record write failed" >&2
    [[ $rc -eq 0 ]] && rc=1
  fi
  echo "Restore drill result=$result batch=$batch_id manifest_anchor=$anchor_state $detail"
  exit "$rc"
}
trap cleanup_and_record EXIT
trap 'result=failed; detail="${detail} interrupted=int"; exit 130' INT
trap 'result=failed; detail="${detail} interrupted=term"; exit 143' TERM

fail_drill() { detail="$1"; echo "ERROR: $2" >&2; exit "${3:-1}"; }

[[ -f "$MANIFEST" && -r "$MANIFEST" ]] || fail_drill "manifest_missing" "manifest not found/readable: $MANIFEST" 1
[[ -r "$IDENTITY_FILE" ]] || fail_drill "identity_unreadable" "backup identity is not readable" 2
manifest_dir="$(cd -- "$(dirname -- "$MANIFEST")" && pwd -P)"
manifest_sha="$(sha256sum "$MANIFEST" | cut -d' ' -f1)"
if [[ -n "$EXPECTED_ANCHOR" ]]; then
  if [[ "$manifest_sha" == "$EXPECTED_ANCHOR" ]]; then anchor_state="verified"
  else anchor_state="mismatch"; fail_drill "manifest_anchor_mismatch" "manifest sha256 does not match off-machine anchor; not decrypting" 1; fi
else
  anchor_state="missing"; cap_incomplete=1
fi

parsed="$("$PYTHON_BIN" "$COMMON" parse-manifest "$MANIFEST" 9>&-)" || {
  rc=$?
  if [[ $rc -eq 2 ]]; then fail_drill "manifest_format_unknown" "manifest format unknown/missing" 2
  else fail_drill "manifest_parse_failed" "manifest strict parse failed; not decrypting" 1; fi
}
mf_get() { printf '%s\n' "$parsed" | sed -n "s/^$1=//p" | head -n 1; }
manifest_version="$(mf_get manifest_version)"
batch_id="$(mf_get batch_id)"; [[ -n "$batch_id" ]] || batch_id="legacy-v1"
[[ "$manifest_version" == "1" ]] && cap_incomplete=1

db_name_file="$(mf_get database_backup)"; uploads_name_file="$(mf_get uploads_backup)"
db_cipher="$manifest_dir/$db_name_file"; uploads_cipher="$manifest_dir/$uploads_name_file"
verify_cipher() { # path bytes sha label
  local path="$1" bytes="$2" sha="$3" label="$4"
  [[ -f "$path" && ! -L "$path" ]] || fail_drill "${label}_missing" "$label ciphertext missing" 1
  [[ "$(stat -c %s "$path")" == "$bytes" ]] || fail_drill "${label}_size_mismatch" "$label ciphertext size mismatch" 1
  [[ "$(sha256sum "$path" | cut -d' ' -f1)" == "$sha" ]] || fail_drill "${label}_sha_mismatch" "$label ciphertext sha256 mismatch" 1
  [[ -f "$path.sha256" ]] || fail_drill "${label}_sha_file_missing" "$label .sha256 file missing" 1
  local recorded
  recorded="$(cut -d' ' -f1 "$path.sha256")"
  [[ "$recorded" == "$sha" ]] || fail_drill "${label}_sha_file_mismatch" "$label .sha256 file does not match manifest" 1
}
verify_cipher "$db_cipher" "$(mf_get database_backup_bytes)" "$(mf_get database_backup_sha256)" "database"
verify_cipher "$uploads_cipher" "$(mf_get uploads_backup_bytes)" "$(mf_get uploads_backup_sha256)" "uploads"

# Disk space precheck before decrypt.
cipher_total=$(( $(stat -c %s "$db_cipher") + $(stat -c %s "$uploads_cipher") ))
avail_kb="$(df -Pk "$TMP_BASE" | awk 'NR==2 {print $4}')"
if [[ "$avail_kb" =~ ^[0-9]+$ ]] && (( avail_kb * 1024 < cipher_total * 4 )); then
  fail_drill "disk_space_insufficient" "insufficient temp disk space; not decrypting" 1
fi

tmp_dir="$(mktemp -d "$TMP_BASE/shangqing-restore-drill.XXXXXXXX")" || fail_drill "tmp_create_failed" "cannot create temp dir" 2
chmod 700 "$tmp_dir"
printf 'batch=%s started=%s\n' "$batch_id" "$(date -Is)" > "$tmp_dir/.marker"; chmod 600 "$tmp_dir/.marker"

"$AGE_BIN" -d -i "$IDENTITY_FILE" -o "$tmp_dir/database.sql" "$db_cipher" 9>&- \
  || fail_drill "database_decrypt_failed" "database age decrypt failed" 1
[[ -s "$tmp_dir/database.sql" ]] || fail_drill "database_plaintext_empty" "decrypted database dump is empty" 1
grep -q "CREATE TABLE" "$tmp_dir/database.sql" || fail_drill "database_dump_structure_missing" "decrypted dump has no CREATE TABLE" 1
"$AGE_BIN" -d -i "$IDENTITY_FILE" -o "$tmp_dir/uploads.tar" "$uploads_cipher" 9>&- \
  || fail_drill "uploads_decrypt_failed" "uploads age decrypt failed" 1
[[ -s "$tmp_dir/uploads.tar" ]] || fail_drill "uploads_plaintext_empty" "decrypted uploads archive is empty" 1

drill_db="${RESTORE_DRILL_DB:-saas_restore_drill_$(date +%Y%m%d%H%M%S)_$$_$RANDOM}"
[[ "$drill_db" =~ ^saas_restore_drill_[A-Za-z0-9_]+$ ]] || fail_drill "drill_db_name_invalid" "RESTORE_DRILL_DB invalid" 2
existing="$(mysql_admin -e "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME='$drill_db';" 2>/dev/null | tr -d '[:space:]')"
[[ "$existing" == "0" ]] || fail_drill "drill_db_already_exists" "drill database already exists; refusing to drop it" 1
mysql_admin -e "CREATE DATABASE \`$drill_db\` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;" >/dev/null \
  || fail_drill "drill_db_create_failed" "cannot create drill database" 1
db_created=1
"$MYSQL_BIN" -u "$MYSQL_ADMIN_USER" "$drill_db" 9>&- < "$tmp_dir/database.sql" \
  || fail_drill "database_import_failed" "database import into drill db failed" 1

"$PYTHON_BIN" "$COMMON" expectation-sql 9>&- > "$tmp_dir/expectations.sql" || fail_drill "expectation_sql_failed" "cannot build expectation queries" 1
"$MYSQL_BIN" -u "$MYSQL_ADMIN_USER" --batch --skip-column-names "$drill_db" 9>&- \
  < "$tmp_dir/expectations.sql" > "$tmp_dir/expectations.tsv" \
  || fail_drill "expectation_query_failed" "expectation queries failed (missing key table?)" 1
expectations="$("$PYTHON_BIN" "$COMMON" summarize-expectations 9>&- < "$tmp_dir/expectations.tsv")" \
  || fail_drill "expectation_summarize_failed" "expectation summarisation failed" 1
exp_get() { printf '%s\n' "$expectations" | sed -n "s/^$1=//p" | head -n 1; }

if [[ "$manifest_version" == "2" ]]; then
  for key in schema_ledger_count schema_applied_count schema_non_applied_count \
             schema_ledger_digest schema_table_inventory_sha256 \
             schema_trigger_inventory_sha256 table_count; do
    [[ "$(exp_get "$key")" == "$(mf_get "$key")" ]] \
      || fail_drill "schema_mismatch_$key" "restored $key does not match manifest" 1
  done
  while IFS= read -r key; do
    [[ "$(exp_get "$key")" == "$(mf_get "$key")" ]] \
      || fail_drill "expectation_mismatch_$key" "restored $key does not match manifest" 1
  done < <(printf '%s\n' "$parsed" | grep -E '^(rows_|cross_)' | cut -d= -f1)
else
  [[ "$(exp_get table_count)" =~ ^[1-9][0-9]*$ ]] \
    || fail_drill "v1_no_tables" "v1 restore produced no tables" 1
fi
# Orphans must be zero; objects outside dump scope must be zero.
while IFS= read -r key; do
  [[ "$(exp_get "$key")" == "0" ]] || fail_drill "orphan_nonzero_$key" "orphan count nonzero: $key" 1
done < <(printf '%s\n' "$expectations" | grep -E '^orphan_' | cut -d= -f1)
[[ "$(exp_get object_views)" == "0" && "$(exp_get object_routines)" == "0" && "$(exp_get object_events)" == "0" ]] \
  || fail_drill "unexpected_objects" "views/routines/events present in restored db" 1

# Uploads: inventory from tar, safe extract, inventory from tree; three-way.
tar_inventory="$("$PYTHON_BIN" "$COMMON" inventory-tar "$tmp_dir/uploads.tar" 9>&-)" \
  || fail_drill "uploads_inventory_failed" "uploads archive entry validation/inventory failed" 1
install -d -m 700 "$tmp_dir/extracted"
extract_inventory="$("$PYTHON_BIN" "$COMMON" inventory-tar "$tmp_dir/uploads.tar" --extract-dir "$tmp_dir/extracted" 9>&-)" \
  || fail_drill "uploads_extract_failed" "uploads safe extraction failed" 1
tree_inventory="$("$PYTHON_BIN" "$COMMON" inventory-dir "$tmp_dir/extracted/uploads" 9>&-)" \
  || fail_drill "uploads_tree_inventory_failed" "extracted uploads tree validation failed" 1
[[ "$tar_inventory" == "$extract_inventory" && "$tar_inventory" == "$tree_inventory" ]] \
  || fail_drill "uploads_inventory_three_way_mismatch" "uploads inventory three-way mismatch" 1
if [[ "$manifest_version" == "2" ]]; then
  for key in uploads_file_count uploads_entry_count uploads_total_bytes uploads_inventory_sha256; do
    actual="$(printf '%s\n' "$tar_inventory" | sed -n "s/^$key=//p" | head -n 1)"
    [[ "$actual" == "$(mf_get "$key")" ]] \
      || fail_drill "uploads_mismatch_$key" "uploads $key does not match manifest" 1
  done
fi

detail="database=verified uploads=verified cleanup=pending"
if [[ $cap_incomplete -eq 1 ]]; then
  result="incomplete"
  detail="database=verified uploads=verified capped=incomplete"
  exit 3
fi
result="passed"
detail="database=verified uploads=verified schema=verified"
exit 0
