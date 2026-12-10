#!/usr/bin/env bash
# M2-2 database export subject (route C, M1 design section 3.2/5):
# non-InnoDB preflight gate, fixed single-transaction mysqldump parameters,
# dump completeness checks, age encryption of the staging ciphertext.
# This script publishes only the database ciphertext into BACKUP_DIR; it
# does not write a manifest, pending/completion records or latest, and it
# never stops the application or sets super_read_only.
set -euo pipefail
umask 077

DB_NAME="${DB_NAME:-saas_billing}"
# No root default: the backup account is a dedicated least-privilege
# account (target-database SELECT + TRIGGER). Missing or root fails closed;
# real grants are verified in M7, not claimed here.
DB_USER="${DB_USER:-}"
DB_PASSWORD="${DB_PASSWORD:-}"
DB_HOST="${DB_HOST:-127.0.0.1}"
DB_PORT="${DB_PORT:-3306}"
BACKUP_DIR="${BACKUP_DIR:-./backups}"
AGE_BIN="${AGE_BIN:-age}"
AGE_RECIPIENTS_FILE="${AGE_RECIPIENTS_FILE:-}"
MYSQL_BIN="${MYSQL_BIN:-mysql}"
MYSQLDUMP_BIN="${MYSQLDUMP_BIN:-mysqldump}"

fail() { echo "ERROR: $*" >&2; exit "${2:-1}"; }

[[ -n "$DB_USER" ]] || fail "DB_USER must name the dedicated backup account" 2
[[ "${DB_USER,,}" != "root" ]] || fail "DB_USER must not be root; use the dedicated backup account" 2
[[ "$DB_USER" != -* && "$DB_HOST" != -* ]] || fail "DB_USER/DB_HOST must not start with '-'" 2
[[ "$DB_NAME" =~ ^[A-Za-z0-9_][A-Za-z0-9_$-]*$ ]] || fail "DB_NAME is not a plain database identifier" 2
[[ "$DB_PORT" =~ ^[0-9]+$ ]] && (( 10#$DB_PORT >= 1 && 10#$DB_PORT <= 65535 )) || fail "DB_PORT is invalid" 2
if [[ -z "$AGE_RECIPIENTS_FILE" || ! -f "$AGE_RECIPIENTS_FILE" || ! -s "$AGE_RECIPIENTS_FILE" ]]; then
  fail "AGE_RECIPIENTS_FILE must name a non-empty age recipients file"
fi
for bin in "$AGE_BIN" "$MYSQL_BIN" "$MYSQLDUMP_BIN" sha256sum; do
  command -v "$bin" >/dev/null 2>&1 || fail "required executable not found: $bin" 2
done

mkdir -p "$BACKUP_DIR"
STAMP="$(date +%Y%m%d-%H%M%S)"
# Caller (shangqing-backup.sh) may pin the staging directory (BACKUP_DIR) and
# the exact batch filename.
if [[ -n "${BACKUP_BASENAME:-}" ]]; then
  [[ "$BACKUP_BASENAME" =~ ^[A-Za-z0-9][A-Za-z0-9._-]*\.sql\.age$ ]] || {
    echo "BACKUP_BASENAME must be a plain *.sql.age filename" >&2
    exit 1
  }
  OUT="$BACKUP_DIR/$BACKUP_BASENAME"
else
  OUT="$BACKUP_DIR/${DB_NAME}-${STAMP}.sql.age"
fi
if [[ -e "$OUT" || -L "$OUT" ]]; then
  echo "Refusing to overwrite existing backup: $OUT" >&2
  exit 1
fi

# The password reaches mysql/mysqldump only through MYSQL_PWD in that
# child's environment; it is never an argument and never logged. The
# original DB_PASSWORD variable is always removed from the child
# environment (it may itself be an exported variable inherited from the
# caller), and with no password configured any stale MYSQL_PWD from the
# parent environment is removed too, so a leftover credential can never
# be picked up. Child stderr is discarded so a broken client cannot echo
# credentials or connection details into the journal; failures report
# stage + exit code.
run_db_client() {
  if [[ -n "$DB_PASSWORD" ]]; then
    env -u DB_PASSWORD MYSQL_PWD="$DB_PASSWORD" "$@"
  else
    env -u MYSQL_PWD -u DB_PASSWORD "$@"
  fi
}

# Read-only preflight query. DATABASE() is the target database passed as
# the positional argument, so the inventory cannot drift to another schema.
db_query() {
  local sql="$1"
  run_db_client "$MYSQL_BIN" -h "$DB_HOST" -P "$DB_PORT" -u "$DB_USER" \
    --default-character-set=utf8mb4 --batch --skip-column-names \
    --binary-mode --local-infile=0 "$DB_NAME" -e "$sql" 2>/dev/null
}

# --- M2-2.1 non-InnoDB gate -------------------------------------------------
# Business tables are every BASE TABLE in the target schema. Views have
# TABLE_TYPE='VIEW' and are excluded here (counted separately below);
# system schemas are excluded by TABLE_SCHEMA=DATABASE(). The full table
# list (not only key tables) is inventoried, so no business table is
# skipped. Empty/unknown engine, malformed or duplicate rows, an empty
# result, or a failed query all fail the whole batch before any export.
TABLE_INVENTORY_SQL="SELECT TABLE_NAME, IFNULL(ENGINE,'') FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_TYPE='BASE TABLE' ORDER BY TABLE_NAME"
inventory_status=0
inventory="$(db_query "$TABLE_INVENTORY_SQL")" || inventory_status=$?
if (( inventory_status != 0 )); then
  printf 'ERROR: table engine inventory query failed with exit code %d; not exporting\n' "$inventory_status" >&2
  exit 1
fi
TABLE_COUNT=0
non_innodb=()
declare -A seen_tables=()
while IFS= read -r line; do
  [[ -n "$line" ]] || continue
  table_name="${line%%$'\t'*}"
  engine="${line#*$'\t'}"
  if [[ "$line" != *$'\t'* || -z "$table_name" || "$engine" == *$'\t'* ]]; then
    fail "table engine inventory is malformed; not exporting"
  fi
  if [[ -n "${seen_tables[$table_name]:-}" ]]; then
    fail "table engine inventory contains a duplicate table; not exporting"
  fi
  seen_tables["$table_name"]=1
  TABLE_COUNT=$((TABLE_COUNT + 1))
  if [[ "$engine" != "InnoDB" ]]; then
    non_innodb+=("$table_name")
  fi
done <<< "$inventory"
if (( TABLE_COUNT == 0 )); then
  fail "table engine inventory is empty or incomplete; not exporting"
fi
if (( ${#non_innodb[@]} > 0 )); then
  # Table names go to stderr (journal) only, never to an alert body.
  printf 'ERROR: non-InnoDB or unknown-engine tables present (%d): %s; not exporting\n' \
    "${#non_innodb[@]}" "$(IFS=,; echo "${non_innodb[*]}")" >&2
  exit 1
fi

# Views/routines/events are outside the export scope: --routines/--events
# are not used and any such object voids the batch (M1 3.2/3.3). Counts
# are re-collected after the export to catch objects created mid-window.
# Visibility of these counts under least privilege is an M7 blocking
# check; a zero here is not claimed as proof until then.
OBJECT_COUNT_SQL="SELECT (SELECT COUNT(*) FROM information_schema.VIEWS WHERE TABLE_SCHEMA=DATABASE()), (SELECT COUNT(*) FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA=DATABASE()), (SELECT COUNT(*) FROM information_schema.EVENTS WHERE EVENT_SCHEMA=DATABASE())"
check_objects_zero() {
  local stage="$1" status=0 out views routines events extra
  out="$(db_query "$OBJECT_COUNT_SQL")" || status=$?
  if (( status != 0 )); then
    printf 'ERROR: object inventory query (%s) failed with exit code %d; batch void\n' "$stage" "$status" >&2
    return 1
  fi
  IFS=$'\t' read -r views routines events extra <<< "$out"
  if [[ -n "${extra:-}" || ! "$views" =~ ^[0-9]+$ || ! "$routines" =~ ^[0-9]+$ || ! "$events" =~ ^[0-9]+$ ]]; then
    printf 'ERROR: object inventory (%s) is malformed; batch void\n' "$stage" >&2
    return 1
  fi
  if (( 10#$views != 0 || 10#$routines != 0 || 10#$events != 0 )); then
    printf 'ERROR: views/routines/events present (%s): views=%s routines=%s events=%s; batch void\n' \
      "$stage" "$views" "$routines" "$events" >&2
    return 1
  fi
}
check_objects_zero "before export" || exit 1

# --- M2-2.2 fixed single-transaction export --------------------------------
# Fixed parameter list (M1 3.2). --set-gtid-purged=OFF: GTID_PURGED needs
# SUPER at import and must never be required by the restricted restore
# drill. --no-tablespaces avoids the PROCESS requirement; --routines is
# deliberately absent (MySQL 8.0 would require global SELECT) and
# --events is absent, matching the object gate above.
MYSQLDUMP=(
  "$MYSQLDUMP_BIN"
  -h "$DB_HOST"
  -P "$DB_PORT"
  -u "$DB_USER"
  --default-character-set=utf8mb4
  --single-transaction
  --quick
  --no-tablespaces
  --triggers
  --set-gtid-purged=OFF
  "$DB_NAME"
)
# dump_parameters_sha256 is computed from the actual argv above, with the
# connection-identity values (host/port/user/database) replaced by fixed
# placeholders so the digest identifies the parameter set without encoding
# environment identity. Any parameter change changes the digest.
dump_parameters_sha256="$(
  {
    printf '%s\0' "shangqing-dump-parameters-v1"
    skip_next=""
    first=1
    for token in "${MYSQLDUMP[@]}"; do
      if [[ $first -eq 1 ]]; then printf '%s\0' "mysqldump"; first=0; continue; fi
      if [[ -n "$skip_next" ]]; then
        printf '%s\0' "$skip_next"
        skip_next=""
        continue
      fi
      case "$token" in
        -h) printf '%s\0' "-h"; skip_next="<host>" ;;
        -P) printf '%s\0' "-P"; skip_next="<port>" ;;
        -u) printf '%s\0' "-u"; skip_next="<backup_user>" ;;
        "$DB_NAME") printf '%s\0' "<db_name>" ;;
        *) printf '%s\0' "$token" ;;
      esac
    done
  } | sha256sum | cut -d' ' -f1
)"
[[ "$dump_parameters_sha256" =~ ^[0-9a-f]{64}$ ]] || fail "cannot compute dump parameter digest"

TMP_SQL=""
TMP_AGE=""
TMP_ERR=""
cleanup() {
  # Capturable paths (success, failure, INT/TERM) remove plaintext staging.
  # SIGKILL/power loss cannot run this; residual staging is then blocked
  # and manually dispositioned by the caller gate, never auto-deleted
  # sight unseen and never claimed solved here.
  if [[ -n "$TMP_SQL" ]]; then rm -f -- "$TMP_SQL"; fi
  if [[ -n "$TMP_AGE" ]]; then rm -f -- "$TMP_AGE"; fi
  if [[ -n "$TMP_ERR" ]]; then rm -f -- "$TMP_ERR"; fi
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
TMP_SQL="$(mktemp "$BACKUP_DIR/.${DB_NAME}-${STAMP}.XXXXXX.tmp")"
TMP_AGE="$(mktemp "$BACKUP_DIR/.${DB_NAME}-${STAMP}.XXXXXX.tmp")"
TMP_ERR="$(mktemp "$BACKUP_DIR/.${DB_NAME}-${STAMP}.XXXXXX.tmp")"

# Lower bound of the real snapshot moment (the consistent snapshot is
# established after process start); never presented as the exact time.
database_dump_started_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
DUMP_STATUS=0
run_db_client "${MYSQLDUMP[@]}" > "$TMP_SQL" 2> "$TMP_ERR" || DUMP_STATUS=$?
if (( DUMP_STATUS != 0 )); then
  printf 'ERROR: mysqldump failed with exit code %d\n' "$DUMP_STATUS" >&2
  exit "$DUMP_STATUS"
fi
rm -f -- "$TMP_ERR"; TMP_ERR=""

# --- M2-2.3 export completeness --------------------------------------------
if [[ ! -s "$TMP_SQL" ]]; then
  echo "Refusing to encrypt an empty database dump: $OUT" >&2
  exit 1
fi
last_line="$(tail -n 1 -- "$TMP_SQL")"
if [[ ! "$last_line" =~ ^--\ Dump\ completed\ on\ .+ ]]; then
  fail "database dump is missing its completion marker; batch void"
fi
create_table_count="$(grep -c '^CREATE TABLE `' -- "$TMP_SQL" || true)"
if [[ ! "$create_table_count" =~ ^[0-9]+$ ]] || (( 10#$create_table_count != TABLE_COUNT )); then
  printf 'ERROR: CREATE TABLE count %s does not match inventoried business table count %d; batch void\n' \
    "${create_table_count:-unknown}" "$TABLE_COUNT" >&2
  exit 1
fi
if grep -Eq '^CREATE (PROCEDURE|FUNCTION|VIEW)[[:space:]]|^CREATE DEFINER=.*[[:space:]](PROCEDURE|FUNCTION|VIEW)[[:space:]]|^CREATE ALGORITHM=.*[[:space:]]VIEW[[:space:]]' -- "$TMP_SQL"; then
  fail "database dump contains a view/routine definition outside backup scope; batch void"
fi
check_objects_zero "after export" || exit 1

# age writes binary output to stdout; direct redirection avoids text
# conversion. Remove both database-password variables before starting the
# unrelated age process.
AGE_STATUS=0
env -u MYSQL_PWD -u DB_PASSWORD "$AGE_BIN" -R "$AGE_RECIPIENTS_FILE" "$TMP_SQL" > "$TMP_AGE" || AGE_STATUS=$?
if (( AGE_STATUS != 0 )); then
  printf 'ERROR: age encryption failed with exit code %d\n' "$AGE_STATUS" >&2
  exit "$AGE_STATUS"
fi
if [[ ! -s "$TMP_AGE" ]]; then
  echo "Refusing to publish an empty encrypted backup: $OUT" >&2
  exit 1
fi
# Remove the private plaintext staging file before publishing ciphertext.
rm -f -- "$TMP_SQL"
TMP_SQL=""

# Same-directory rename is atomic. -n plus the source check prevents a race
# from replacing an existing backup created after the initial collision check.
mv -n -- "$TMP_AGE" "$OUT"
if [[ -e "$TMP_AGE" || -L "$TMP_AGE" || ! -s "$OUT" ]]; then
  echo "Refusing to overwrite or publish an invalid encrypted backup: $OUT" >&2
  exit 1
fi
TMP_AGE=""
echo "Encrypted backup created: $OUT"
printf 'dump_parameters_sha256=%s\n' "$dump_parameters_sha256"
printf 'database_table_count=%d\n' "$TABLE_COUNT"
printf 'database_dump_started_at=%s\n' "$database_dump_started_at"
