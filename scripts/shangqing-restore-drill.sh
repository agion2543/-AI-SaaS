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
drill_user=""; drill_user_created=0; drill_password=""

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

atomic_record() { # text; fsynced temp + rename, latest is commit point
  "$PYTHON_BIN" "$COMMON" atomic-record --latest "$DRILL_LATEST" --line "$1" 9>&- >/dev/null 2>&1
}
commit_record() { # text; log append+fsync first, latest rename last
  "$PYTHON_BIN" "$COMMON" commit-record --latest "$DRILL_LATEST" --log "$DRILL_LOG" --line "$1" 9>&- >/dev/null 2>&1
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
if residual_dbs="$(mysql_admin -e "SELECT SCHEMA_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME LIKE 'saas_restore_drill_%';" 2>/dev/null)"; then
  if [[ -n "$residual_dbs" ]]; then
    echo "ALERT residual restore-drill databases present (manual review, not deleted)" >&2
    residual=1
  fi
else
  echo "ALERT residual restore-drill database query failed; capping at incomplete" >&2
  residual=1
fi
if residual_users="$(mysql_admin -e "SELECT User FROM mysql.user WHERE User LIKE 'sq_drill_%';" 2>/dev/null)"; then
  if [[ -n "$residual_users" ]]; then
    echo "ALERT residual restore-drill users present (manual review, not deleted)" >&2
    residual=1
  fi
else
  echo "ALERT residual restore-drill user query failed; capping at incomplete" >&2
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
  if [[ $drill_user_created -eq 1 && -n "$drill_user" ]]; then
    if ! mysql_admin -e "DROP USER IF EXISTS '$drill_user'@'localhost';" >/dev/null 2>&1; then cleanup_failed=1; fi
    remaining_user="$(mysql_admin -e "SELECT COUNT(*) FROM mysql.user WHERE User='$drill_user';" 2>/dev/null | tr -d '[:space:]')"
    [[ "$remaining_user" == "0" ]] || cleanup_failed=1
  fi
  drill_password=""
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
    [[ $rc -eq 0 || $rc -eq 3 ]] && rc=1
  fi
  if [[ "$result" == "passed" && $cap_incomplete -eq 1 ]]; then
    result="incomplete"; rc=3
  fi
  local duration=$(( $(date +%s) - start_epoch ))
  local line
  line="$(date -Is) result=$result batch=$batch_id manifest_version=$manifest_version manifest_anchor=$anchor_state duration_seconds=$duration $detail"
  if commit_record "$line"; then
    record_written=1
  else
    # Log-first commit: latest still holds the previous non-passed record.
    echo "ALERT restore drill record write failed; latest not advanced" >&2
    [[ $rc -eq 0 || $rc -eq 3 ]] && rc=1
  fi
  echo "Restore drill result=$result batch=$batch_id manifest_anchor=$anchor_state $detail"
  exit "$rc"
}
trap cleanup_and_record EXIT
trap 'result=failed; detail="${detail} interrupted=int"; exit 130' INT
trap 'result=failed; detail="${detail} interrupted=term"; exit 143' TERM

fail_drill() { detail="$1"; echo "ERROR: $2" >&2; exit "${3:-1}"; }

[[ -f "$MANIFEST" && ! -L "$MANIFEST" && -r "$MANIFEST" ]] || fail_drill "manifest_missing" "manifest not found/readable: $MANIFEST" 1
[[ -r "$IDENTITY_FILE" ]] || fail_drill "identity_unreadable" "backup identity is not readable" 2
manifest_dir="$(cd -- "$(dirname -- "$MANIFEST")" && pwd -P)"
tmp_dir="$(mktemp -d "$TMP_BASE/shangqing-restore-drill.XXXXXXXX")" || fail_drill "tmp_create_failed" "cannot create temp dir" 2
chmod 700 "$tmp_dir"
printf 'batch=unknown started=%s\n' "$(date -Is)" > "$tmp_dir/.marker"; chmod 600 "$tmp_dir/.marker"
install -d -m 700 "$tmp_dir/snapshot"
# Snapshot binding: only the private copies are hashed, parsed and decrypted,
# so swapping the source files afterwards cannot change what is verified.
"$PYTHON_BIN" "$COMMON" snapshot-copy "$MANIFEST" "$tmp_dir/snapshot/manifest.txt" 9>&- \
  || fail_drill "manifest_snapshot_failed" "cannot snapshot manifest" 1
MANIFEST_SNAPSHOT="$tmp_dir/snapshot/manifest.txt"
manifest_sha="$(sha256sum "$MANIFEST_SNAPSHOT" | cut -d' ' -f1)"
if [[ -n "$EXPECTED_ANCHOR" ]]; then
  if [[ "$manifest_sha" == "$EXPECTED_ANCHOR" ]]; then anchor_state="verified"
  else anchor_state="mismatch"; fail_drill "manifest_anchor_mismatch" "manifest sha256 does not match off-machine anchor; not decrypting" 1; fi
else
  anchor_state="missing"; cap_incomplete=1
fi

parsed="$("$PYTHON_BIN" "$COMMON" parse-manifest "$MANIFEST_SNAPSHOT" 9>&-)" || {
  rc=$?
  if [[ $rc -eq 2 ]]; then fail_drill "manifest_format_unknown" "manifest format unknown/missing" 2
  else fail_drill "manifest_parse_failed" "manifest strict parse failed; not decrypting" 1; fi
}
mf_get() { printf '%s\n' "$parsed" | sed -n "s/^$1=//p" | head -n 1; }
manifest_version="$(mf_get manifest_version)"
batch_id="$(mf_get batch_id)"; [[ -n "$batch_id" ]] || batch_id="legacy-v1"
[[ "$manifest_version" == "1" ]] && cap_incomplete=1

db_name_file="$(mf_get database_backup)"; uploads_name_file="$(mf_get uploads_backup)"
snapshot_cipher() { # source_name label -> sets SNAPSHOT_PATH
  local src="$manifest_dir/$1" label="$2"
  [[ -f "$src" && ! -L "$src" ]] || fail_drill "${label}_missing" "$label ciphertext missing" 1
  [[ -f "$src.sha256" && ! -L "$src.sha256" ]] || fail_drill "${label}_sha_file_missing" "$label .sha256 file missing" 1
  "$PYTHON_BIN" "$COMMON" snapshot-copy "$src" "$tmp_dir/snapshot/$1" 9>&- \
    || fail_drill "${label}_snapshot_failed" "cannot snapshot $label ciphertext" 1
  "$PYTHON_BIN" "$COMMON" snapshot-copy "$src.sha256" "$tmp_dir/snapshot/$1.sha256" 9>&- \
    || fail_drill "${label}_snapshot_failed" "cannot snapshot $label .sha256" 1
  SNAPSHOT_PATH="$tmp_dir/snapshot/$1"
}
verify_cipher() { # path bytes sha label (private snapshot copy only)
  local path="$1" bytes="$2" sha="$3" label="$4"
  [[ "$(stat -c %s "$path")" == "$bytes" ]] || fail_drill "${label}_size_mismatch" "$label ciphertext size mismatch" 1
  [[ "$(sha256sum "$path" | cut -d' ' -f1)" == "$sha" ]] || fail_drill "${label}_sha_mismatch" "$label ciphertext sha256 mismatch" 1
  local recorded
  recorded="$(cut -d' ' -f1 "$path.sha256")"
  [[ "$recorded" == "$sha" ]] || fail_drill "${label}_sha_file_mismatch" "$label .sha256 file does not match manifest" 1
}
snapshot_cipher "$db_name_file" "database"; db_cipher="$SNAPSHOT_PATH"
snapshot_cipher "$uploads_name_file" "uploads"; uploads_cipher="$SNAPSHOT_PATH"
verify_cipher "$db_cipher" "$(mf_get database_backup_bytes)" "$(mf_get database_backup_sha256)" "database"
verify_cipher "$uploads_cipher" "$(mf_get uploads_backup_bytes)" "$(mf_get uploads_backup_sha256)" "uploads"

# Disk space precheck before decrypt; any failure to measure fails closed.
cipher_total=$(( $(stat -c %s "$db_cipher") + $(stat -c %s "$uploads_cipher") ))
uploads_expanded=0
[[ "$manifest_version" == "2" ]] && uploads_expanded="$(mf_get uploads_total_bytes)"
avail_kb="$(df -Pk "$TMP_BASE" 9>&- 2>/dev/null | awk 'NR==2 {print $4}')"
if [[ ! "$avail_kb" =~ ^[0-9]+$ ]]; then
  fail_drill "disk_space_unknown" "cannot measure temp disk space; not decrypting" 1
fi
if (( avail_kb * 1024 < cipher_total * 4 + uploads_expanded )); then
  fail_drill "disk_space_insufficient" "insufficient temp disk space; not decrypting" 1
fi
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
# P0 isolation: the untrusted dump is imported ONLY as an ephemeral user whose
# sole grants are on this drill database (no FILE/SUPER/GRANT OPTION, no
# cross-database access). Admin credentials never execute dump content.
drill_user="sq_drill_$(od -An -N6 -tx1 /dev/urandom | tr -d ' \n')"
[[ "$drill_user" =~ ^sq_drill_[0-9a-f]{12}$ ]] || fail_drill "drill_user_name_invalid" "drill user name invalid" 2
existing_user="$(mysql_admin -e "SELECT COUNT(*) FROM mysql.user WHERE User='$drill_user';" 2>/dev/null | tr -d '[:space:]')"
[[ "$existing_user" == "0" ]] || fail_drill "drill_user_already_exists" "drill user already exists; refusing" 1
drill_password="$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')"
[[ "$drill_password" =~ ^[0-9a-f]{48}$ ]] || fail_drill "drill_password_invalid" "cannot generate drill password" 2
mysql_admin >/dev/null 2>&1 <<SQL || fail_drill "drill_user_create_failed" "cannot create restricted drill user" 1
CREATE USER '$drill_user'@'localhost' IDENTIFIED BY '$drill_password';
GRANT SELECT, INSERT, UPDATE, DELETE, CREATE, DROP, ALTER, INDEX, REFERENCES,
  TRIGGER, CREATE TEMPORARY TABLES, LOCK TABLES, CREATE VIEW, SHOW VIEW
  ON \`$drill_db\`.* TO '$drill_user'@'localhost';
SQL
drill_user_created=1
grants="$(mysql_admin -e "SHOW GRANTS FOR '$drill_user'@'localhost';" 2>/dev/null)" \
  || fail_drill "drill_grants_unreadable" "cannot verify drill user grants" 1
# Every grant line must be USAGE or scoped to exactly this drill database,
# with no dangerous privilege.
while IFS= read -r grant_line; do
  [[ -n "$grant_line" ]] || continue
  case "$grant_line" in
    "GRANT USAGE ON *.* TO "*) ;;
    "GRANT "*" ON \`$drill_db\`.* TO "*)
      case "$grant_line" in
        *" FILE"*|*" SUPER"*|*"GRANT OPTION"*|*"ALL PRIVILEGES"*)
          fail_drill "drill_grants_dangerous" "drill user holds a dangerous privilege" 1 ;;
      esac ;;
    *) fail_drill "drill_grants_unexpected" "drill user grant outside drill database" 1 ;;
  esac
done <<< "$grants"
mysql_drill() { MYSQL_PWD="$drill_password" "$MYSQL_BIN" -u "$drill_user" --batch --skip-column-names "$@" 9>&-; }
MYSQL_PWD="$drill_password" "$MYSQL_BIN" -u "$drill_user" "$drill_db" 9>&- < "$tmp_dir/database.sql" \
  || fail_drill "database_import_failed" "database import into drill db failed" 1

"$PYTHON_BIN" "$COMMON" expectation-sql 9>&- > "$tmp_dir/expectations.sql" || fail_drill "expectation_sql_failed" "cannot build expectation queries" 1
mysql_drill "$drill_db" \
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

# Uploads: bounded tar inventory, manifest compare BEFORE extraction, then
# safe extract and tree inventory; three-way equal.
if [[ "$manifest_version" == "2" ]]; then
  up_max_entries=$(( $(mf_get uploads_entry_count) + 1 ))
  up_max_total="$(mf_get uploads_total_bytes)"
  up_max_file="$up_max_total"
else
  up_max_entries="${RESTORE_UPLOADS_MAX_ENTRIES:-100000}"
  up_max_total="${RESTORE_UPLOADS_MAX_TOTAL_BYTES:-10737418240}"
  up_max_file="${RESTORE_UPLOADS_MAX_FILE_BYTES:-2147483648}"
fi
[[ "$up_max_entries" =~ ^[0-9]+$ && "$up_max_total" =~ ^[0-9]+$ && "$up_max_file" =~ ^[0-9]+$ ]] \
  || fail_drill "uploads_limits_invalid" "uploads limits invalid" 2
tar_inventory="$("$PYTHON_BIN" "$COMMON" inventory-tar "$tmp_dir/uploads.tar" \
  --max-entries "$up_max_entries" --max-file-bytes "$up_max_file" \
  --max-total-bytes "$up_max_total" 9>&-)" \
  || fail_drill "uploads_inventory_failed" "uploads archive entry validation/inventory failed" 1
if [[ "$manifest_version" == "2" ]]; then
  for key in uploads_file_count uploads_entry_count uploads_total_bytes uploads_inventory_sha256; do
    actual="$(printf '%s\n' "$tar_inventory" | sed -n "s/^$key=//p" | head -n 1)"
    [[ "$actual" == "$(mf_get "$key")" ]] \
      || fail_drill "uploads_mismatch_$key" "uploads $key does not match manifest (pre-extract)" 1
  done
fi
install -d -m 700 "$tmp_dir/extracted"
extract_inventory="$("$PYTHON_BIN" "$COMMON" inventory-tar "$tmp_dir/uploads.tar" --extract-dir "$tmp_dir/extracted" \
  --max-entries "$up_max_entries" --max-file-bytes "$up_max_file" \
  --max-total-bytes "$up_max_total" 9>&-)" \
  || fail_drill "uploads_extract_failed" "uploads safe extraction failed" 1
tree_inventory="$("$PYTHON_BIN" "$COMMON" inventory-dir "$tmp_dir/extracted/uploads" \
  --max-entries "$up_max_entries" --max-file-bytes "$up_max_file" \
  --max-total-bytes "$up_max_total" 9>&-)" \
  || fail_drill "uploads_tree_inventory_failed" "extracted uploads tree validation failed" 1
[[ "$tar_inventory" == "$extract_inventory" && "$tar_inventory" == "$tree_inventory" ]] \
  || fail_drill "uploads_inventory_three_way_mismatch" "uploads inventory three-way mismatch" 1

detail="database=verified uploads=verified cleanup=pending"
if [[ $cap_incomplete -eq 1 ]]; then
  result="incomplete"
  detail="database=verified uploads=verified capped=incomplete"
  exit 3
fi
result="passed"
detail="database=verified uploads=verified schema=verified"
exit 0
