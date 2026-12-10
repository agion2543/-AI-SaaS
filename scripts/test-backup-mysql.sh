#!/usr/bin/env bash
# Mock/simulated tests for M2-2 (non-InnoDB gate, fixed mysqldump
# parameters, dump completeness, plaintext cleanup, credential isolation).
# These are NOT real MySQL tests: mysql/mysqldump/age are synthetic mocks.
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
BACKUP_SCRIPT="$SCRIPT_DIR/backup-mysql.sh"
TEST_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/cue-backup-test.XXXXXX")"
trap 'rm -rf -- "$TEST_ROOT"' EXIT
MOCK_BIN="$TEST_ROOT/mock-bin"
RECIPIENTS_FILE="$TEST_ROOT/synthetic-recipients.txt"
SYNTHETIC_DB_PASSWORD='synthetic-only-password-do-not-use'
mkdir -p "$MOCK_BIN"
printf '%s\n' 'age1syntheticrecipientnotarealkey000000000000000000000000000000000000000000000000000000000000' > "$RECIPIENTS_FILE"
PASS=0
ok() { PASS=$((PASS + 1)); echo "ok - $1"; }

cat > "$MOCK_BIN/date" <<'EOF'
#!/usr/bin/env bash
# STAMP call has no -u; database_dump_started_at uses -u.
if [[ "${1:-}" == "-u" ]]; then printf '%s\n' '2026-11-20T12:00:00Z';
else printf '%s\n' '20261120-120000'; fi
EOF

cat > "$MOCK_BIN/mysql" <<'EOF'
#!/usr/bin/env bash
if [[ -n "${MOCK_MYSQL_ARGS_FILE:-}" ]]; then printf '%s\n' "$@" >> "$MOCK_MYSQL_ARGS_FILE"; fi
if [[ -n "${MOCK_MYSQL_PASSWORD_FILE:-}" ]]; then printf '%s' "${MYSQL_PWD-unset}" > "$MOCK_MYSQL_PASSWORD_FILE"; fi
if [[ -n "${MOCK_MYSQL_ENV_FILE:-}" ]]; then printf 'DB_PASSWORD=%s\nMYSQL_PWD=%s\n' "${DB_PASSWORD+set}" "${MYSQL_PWD+set}" > "$MOCK_MYSQL_ENV_FILE"; fi
sql=""
prev=""
for a in "$@"; do [[ "$prev" == "-e" ]] && sql="$a"; prev="$a"; done
case "$sql" in
  *"information_schema.TABLES"*)
    case "${MOCK_ENGINE_MODE:-all-innodb}" in
      all-innodb) printf 'backup_probe\tInnoDB\n' ;;
      two-innodb) printf 'backup_probe\tInnoDB\nother_table\tInnoDB\n' ;;
      myisam) printf 'backup_probe\tInnoDB\nlegacy_table\tMyISAM\n' ;;
      other-engine) printf 'backup_probe\tMEMORY\n' ;;
      empty-engine) printf 'backup_probe\t\n' ;;
      empty-result) : ;;
      malformed) printf 'backup_probe\n' ;;
      duplicate) printf 'backup_probe\tInnoDB\nbackup_probe\tInnoDB\n' ;;
      query-failure) echo "mock mysql error ${MYSQL_PWD:-}" >&2; exit 7 ;;
      *) echo "unknown MOCK_ENGINE_MODE" >&2; exit 64 ;;
    esac
    ;;
  *"information_schema.VIEWS"*)
    count=0
    if [[ -n "${MOCK_OBJECT_CALLS_FILE:-}" ]]; then
      count="$(cat "$MOCK_OBJECT_CALLS_FILE" 2>/dev/null || echo 0)"
      count=$((count + 1)); printf '%s' "$count" > "$MOCK_OBJECT_CALLS_FILE"
    fi
    case "${MOCK_OBJECT_MODE:-zero}" in
      zero) printf '0\t0\t0\n' ;;
      nonzero-pre) printf '1\t0\t0\n' ;;
      nonzero-post) if (( count >= 2 )); then printf '0\t1\t0\n'; else printf '0\t0\t0\n'; fi ;;
      query-failure) exit 8 ;;
      malformed) printf '0\t0\n' ;;
      *) echo "unknown MOCK_OBJECT_MODE" >&2; exit 64 ;;
    esac
    ;;
  *) echo "unexpected mock mysql query" >&2; exit 65 ;;
esac
EOF

cat > "$MOCK_BIN/mysqldump" <<'EOF'
#!/usr/bin/env bash
if [[ -n "${MOCK_DUMP_ARGS_FILE:-}" ]]; then printf '%s\n' "$@" > "$MOCK_DUMP_ARGS_FILE"; fi
if [[ -n "${MOCK_DUMP_PASSWORD_FILE:-}" ]]; then printf '%s' "${MYSQL_PWD-unset}" > "$MOCK_DUMP_PASSWORD_FILE"; fi
if [[ -n "${MOCK_DUMP_ENV_FILE:-}" ]]; then printf 'DB_PASSWORD=%s\nMYSQL_PWD=%s\n' "${DB_PASSWORD+set}" "${MYSQL_PWD+set}" > "$MOCK_DUMP_ENV_FILE"; fi
case "${MOCK_DUMP_MODE:-success}" in
  success)
    cat <<'SQL'
-- synthetic isolated backup fixture; not customer data
CREATE TABLE `backup_probe` (`id` int NOT NULL);
INSERT INTO `backup_probe` VALUES (1);
-- Dump completed on 2026-11-20 12:00:01
SQL
    ;;
  two-tables)
    cat <<'SQL'
CREATE TABLE `backup_probe` (`id` int NOT NULL);
CREATE TABLE `other_table` (`id` int NOT NULL);
-- Dump completed on 2026-11-20 12:00:01
SQL
    ;;
  empty)
    exit 0
    ;;
  missing-end)
    printf '%s\n' 'CREATE TABLE `backup_probe` (`id` int NOT NULL);'
    ;;
  wrong-count)
    cat <<'SQL'
CREATE TABLE `backup_probe` (`id` int NOT NULL);
CREATE TABLE `extra_table` (`id` int NOT NULL);
-- Dump completed on 2026-11-20 12:00:01
SQL
    ;;
  create-view)
    cat <<'SQL'
CREATE TABLE `backup_probe` (`id` int NOT NULL);
CREATE VIEW `probe_view` AS SELECT 1;
-- Dump completed on 2026-11-20 12:00:01
SQL
    ;;
  partial-failure)
    printf '%s\n' '-- partial synthetic output'
    echo "mock dump error ${MYSQL_PWD:-}" >&2
    exit 42
    ;;
  *)
    echo "unknown MOCK_DUMP_MODE" >&2
    exit 64
    ;;
esac
EOF

cat > "$MOCK_BIN/age" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
[[ "$#" -eq 3 && "$1" == '-R' && "$2" == "$AGE_RECIPIENTS_FILE" ]] || {
  echo 'unexpected synthetic age arguments' >&2
  exit 65
}
input="$3"
[[ -s "$input" ]] || { echo 'age input was empty' >&2; exit 66; }
if [[ -n "${MOCK_AGE_ARGS_FILE:-}" ]]; then
  printf '%s\n' "$@" > "$MOCK_AGE_ARGS_FILE"
  printf 'MYSQL_PWD=%s\n' "${MYSQL_PWD+set}" >> "$MOCK_AGE_ARGS_FILE"
  printf 'DB_PASSWORD=%s\n' "${DB_PASSWORD+set}" >> "$MOCK_AGE_ARGS_FILE"
fi
case "${MOCK_AGE_MODE:-success}" in
  success)
    printf '%s\n' 'SYNTHETIC-AGE-MOCK-NOT-REAL-ENCRYPTION'
    base64 < "$input"
    ;;
  empty)
    exit 0
    ;;
  partial-failure)
    printf '%s\n' 'partial synthetic age output'
    exit 43
    ;;
  *)
    echo "unknown MOCK_AGE_MODE" >&2
    exit 64
    ;;
esac
EOF
chmod 700 "$MOCK_BIN/date" "$MOCK_BIN/mysql" "$MOCK_BIN/mysqldump" "$MOCK_BIN/age"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

run_backup() {
  local mode="$1" backup_dir="$2" log_dir="$3"
  mkdir -p "$backup_dir" "$log_dir"
  PATH="$MOCK_BIN:$PATH" \
    MOCK_DUMP_MODE="$mode" \
    MOCK_AGE_MODE="${MOCK_AGE_MODE:-success}" \
    MOCK_ENGINE_MODE="${MOCK_ENGINE_MODE:-all-innodb}" \
    MOCK_OBJECT_MODE="${MOCK_OBJECT_MODE:-zero}" \
    MOCK_OBJECT_CALLS_FILE="$log_dir/object-calls" \
    MOCK_MYSQL_ARGS_FILE="$log_dir/mysql-args" \
    MOCK_MYSQL_PASSWORD_FILE="$log_dir/mysql-password" \
    MOCK_MYSQL_ENV_FILE="$log_dir/mysql-env" \
    MOCK_DUMP_ARGS_FILE="$log_dir/mysqldump-args" \
    MOCK_DUMP_PASSWORD_FILE="$log_dir/mysqldump-password" \
    MOCK_DUMP_ENV_FILE="$log_dir/mysqldump-env" \
    MOCK_AGE_ARGS_FILE="$log_dir/age-args" \
    AGE_BIN=age \
    AGE_RECIPIENTS_FILE="$RECIPIENTS_FILE" \
    BACKUP_DIR="$backup_dir" \
    DB_NAME=synthetic_test_db \
    DB_USER="${DB_USER_OVERRIDE-synthetic_backup_user}" \
    DB_HOST=127.0.0.1 \
    DB_PASSWORD="${DB_PASSWORD_OVERRIDE-$SYNTHETIC_DB_PASSWORD}" \
    MYSQL_PWD=preexisting-synthetic-password \
    bash "$BACKUP_SCRIPT" >"$log_dir/stdout" 2>"$log_dir/stderr"
}

assert_no_temporary_files() {
  local dir="$1"
  if find "$dir" -maxdepth 1 -type f -name '.*.tmp' -print -quit | grep -q .; then
    fail "temporary output was left in $dir"
  fi
}

assert_not_published() { # dir log label
  [[ ! -e "$1/synthetic_test_db-20261120-120000.sql.age" ]] || fail "$3 was published"
  assert_no_temporary_files "$1"
  if grep -q "$SYNTHETIC_DB_PASSWORD" "$2/stdout" "$2/stderr"; then
    fail "$3 leaked the synthetic password into output"
  fi
  ok "$3: failed closed, nothing published, plaintext cleaned, no password in output"
}

# Success: fixed parameters, gate, digest, only ciphertext published.
SUCCESS_DIR="$TEST_ROOT/success path with spaces"
SUCCESS_LOG="$TEST_ROOT/log-success"
run_backup success "$SUCCESS_DIR" "$SUCCESS_LOG" || fail 'synthetic successful encrypted dump was rejected'
SUCCESS_FILE="$SUCCESS_DIR/synthetic_test_db-20261120-120000.sql.age"
grep -Fqx -- "Encrypted backup created: $SUCCESS_FILE" "$SUCCESS_LOG/stdout" || fail 'success status was not visible in stdout'
[[ -s "$SUCCESS_FILE" ]] || fail 'successful encrypted dump was not published as a non-empty file'
grep -q 'SYNTHETIC-AGE-MOCK-NOT-REAL-ENCRYPTION' "$SUCCESS_FILE" || fail 'published file did not contain the synthetic age marker'
if grep -q 'CREATE TABLE' "$SUCCESS_FILE"; then fail 'plaintext SQL appeared in the published artifact'; fi
[[ "$(cat "$SUCCESS_LOG/mysqldump-password")" == "$SYNTHETIC_DB_PASSWORD" ]] || fail 'mysqldump did not receive the synthetic password through MYSQL_PWD'
[[ "$(cat "$SUCCESS_LOG/mysql-password")" == "$SYNTHETIC_DB_PASSWORD" ]] || fail 'mysql gate did not receive the synthetic password through MYSQL_PWD'
# Credential isolation (actual child-environment check by the mocks, not a
# source grep): parent exported DB_PASSWORD and a stale MYSQL_PWD; both DB
# clients must see MYSQL_PWD set (to the expected password, checked above)
# and DB_PASSWORD completely unset.
grep -Fqx -- 'DB_PASSWORD=' "$SUCCESS_LOG/mysql-env" || fail 'mysql child could read DB_PASSWORD'
grep -Fqx -- 'MYSQL_PWD=set' "$SUCCESS_LOG/mysql-env" || fail 'mysql child did not receive MYSQL_PWD'
grep -Fqx -- 'DB_PASSWORD=' "$SUCCESS_LOG/mysqldump-env" || fail 'mysqldump child could read DB_PASSWORD'
grep -Fqx -- 'MYSQL_PWD=set' "$SUCCESS_LOG/mysqldump-env" || fail 'mysqldump child did not receive MYSQL_PWD'
for f in mysqldump-args mysql-args age-args mysql-env mysqldump-env stdout stderr; do
  if grep -q "$SYNTHETIC_DB_PASSWORD" "$SUCCESS_LOG/$f"; then fail "password appeared in $f"; fi
  if grep -q 'preexisting-synthetic-password' "$SUCCESS_LOG/$f"; then fail "stale parent password appeared in $f"; fi
done
grep -q '^MYSQL_PWD=$' "$SUCCESS_LOG/age-args" || fail 'age received MYSQL_PWD in its environment'
grep -q '^DB_PASSWORD=$' "$SUCCESS_LOG/age-args" || fail 'age received DB_PASSWORD in its environment'
[[ "$(stat -c '%a' "$SUCCESS_FILE")" == 600 ]] || fail 'published file permissions were not 0600'
assert_no_temporary_files "$SUCCESS_DIR"
# Exact fixed mysqldump argv (M1 3.2): no --routines/--events, non-root user.
cat > "$TEST_ROOT/expected-dump-args" <<'EOF'
-h
127.0.0.1
-P
3306
-u
synthetic_backup_user
--default-character-set=utf8mb4
--single-transaction
--quick
--no-tablespaces
--triggers
--set-gtid-purged=OFF
synthetic_test_db
EOF
cmp -s "$TEST_ROOT/expected-dump-args" "$SUCCESS_LOG/mysqldump-args" || fail 'mysqldump argv does not exactly match the fixed M1 parameter list'
if grep -qx -- '--routines\|--events' "$SUCCESS_LOG/mysqldump-args"; then fail 'forbidden mysqldump parameter present'; fi
grep -q "TABLE_TYPE='BASE TABLE'" "$SUCCESS_LOG/mysql-args" || fail 'engine gate did not restrict to BASE TABLE (views must be excluded)'
grep -q 'TABLE_SCHEMA=DATABASE()' "$SUCCESS_LOG/mysql-args" || fail 'engine gate did not scope to the target schema'
# Digest recomputed independently from the canonical normalized argv.
EXPECTED_DIGEST="$(
  for t in shangqing-dump-parameters-v1 mysqldump -h '<host>' -P '<port>' -u '<backup_user>' \
    --default-character-set=utf8mb4 --single-transaction --quick --no-tablespaces \
    --triggers --set-gtid-purged=OFF '<db_name>'; do printf '%s\0' "$t"; done \
  | sha256sum | cut -d' ' -f1
)"
grep -Fqx -- "dump_parameters_sha256=$EXPECTED_DIGEST" "$SUCCESS_LOG/stdout" || fail 'dump_parameters_sha256 does not match the canonical actual argv'
grep -Fqx -- 'database_table_count=1' "$SUCCESS_LOG/stdout" || fail 'database_table_count not reported'
grep -Fqx -- 'database_dump_started_at=2026-11-20T12:00:00Z' "$SUCCESS_LOG/stdout" || fail 'database_dump_started_at not reported'
ok 'success: gate passed, exact fixed argv, digest matches argv, ciphertext only, 0600'
ok 'credential isolation with password: mysql/mysqldump see MYSQL_PWD only, DB_PASSWORD unset, age sees neither, no password in args/output'

# No-password configuration: the parent environment carries a synthetic
# DB_PASSWORD and a stale MYSQL_PWD, but the backup is invoked with an
# explicitly empty DB_PASSWORD. Neither DB client (nor age) may inherit
# either variable, so no leftover credential can be picked up.
NOPASS_DIR="$TEST_ROOT/nopass"; NOPASS_LOG="$TEST_ROOT/log-nopass"
DB_PASSWORD="$SYNTHETIC_DB_PASSWORD" MYSQL_PWD=preexisting-synthetic-password \
  DB_PASSWORD_OVERRIDE='' run_backup success "$NOPASS_DIR" "$NOPASS_LOG" \
  || fail 'no-password synthetic dump was rejected'
[[ "$(cat "$NOPASS_LOG/mysql-password")" == 'unset' ]] || fail 'mysql child inherited a stale MYSQL_PWD in no-password mode'
[[ "$(cat "$NOPASS_LOG/mysqldump-password")" == 'unset' ]] || fail 'mysqldump child inherited a stale MYSQL_PWD in no-password mode'
grep -Fqx -- 'DB_PASSWORD=' "$NOPASS_LOG/mysql-env" || fail 'mysql child could read DB_PASSWORD in no-password mode'
grep -Fqx -- 'MYSQL_PWD=' "$NOPASS_LOG/mysql-env" || fail 'mysql child could read MYSQL_PWD in no-password mode'
grep -Fqx -- 'DB_PASSWORD=' "$NOPASS_LOG/mysqldump-env" || fail 'mysqldump child could read DB_PASSWORD in no-password mode'
grep -Fqx -- 'MYSQL_PWD=' "$NOPASS_LOG/mysqldump-env" || fail 'mysqldump child could read MYSQL_PWD in no-password mode'
grep -q '^MYSQL_PWD=$' "$NOPASS_LOG/age-args" || fail 'age received MYSQL_PWD in no-password mode'
grep -q '^DB_PASSWORD=$' "$NOPASS_LOG/age-args" || fail 'age received DB_PASSWORD in no-password mode'
for f in mysqldump-args mysql-args age-args mysql-env mysqldump-env stdout stderr; do
  if grep -q "$SYNTHETIC_DB_PASSWORD" "$NOPASS_LOG/$f"; then fail "password appeared in no-password $f"; fi
  if grep -q 'preexisting-synthetic-password' "$NOPASS_LOG/$f"; then fail "stale parent password appeared in no-password $f"; fi
done
assert_no_temporary_files "$NOPASS_DIR"
ok 'credential isolation without password: mysql/mysqldump/age inherit neither DB_PASSWORD nor stale MYSQL_PWD'

# Two business tables: gate count and CREATE TABLE count agree at 2.
TWO_DIR="$TEST_ROOT/two"; TWO_LOG="$TEST_ROOT/log-two"
MOCK_ENGINE_MODE=two-innodb run_backup two-tables "$TWO_DIR" "$TWO_LOG" || fail 'two-table InnoDB dump was rejected'
grep -Fqx -- 'database_table_count=2' "$TWO_LOG/stdout" || fail 'two-table count not reported'
ok 'two InnoDB business tables exported'

# Non-InnoDB gate failures: mysqldump must not run at all.
for engine_mode in myisam other-engine empty-engine empty-result malformed duplicate query-failure; do
  d="$TEST_ROOT/gate-$engine_mode"; l="$TEST_ROOT/log-gate-$engine_mode"
  if MOCK_ENGINE_MODE="$engine_mode" run_backup success "$d" "$l"; then
    fail "engine gate mode $engine_mode unexpectedly succeeded"
  fi
  [[ ! -e "$l/mysqldump-args" ]] || fail "mysqldump ran despite engine gate failure $engine_mode"
  assert_not_published "$d" "$l" "engine gate $engine_mode"
done

# Object gate: nonzero before export blocks dump; nonzero after voids batch.
d="$TEST_ROOT/obj-pre"; l="$TEST_ROOT/log-obj-pre"
if MOCK_OBJECT_MODE=nonzero-pre run_backup success "$d" "$l"; then fail 'nonzero objects before export unexpectedly succeeded'; fi
[[ ! -e "$l/mysqldump-args" ]] || fail 'mysqldump ran despite nonzero objects before export'
assert_not_published "$d" "$l" 'objects nonzero before export'
for object_mode in nonzero-post query-failure malformed; do
  d="$TEST_ROOT/obj-$object_mode"; l="$TEST_ROOT/log-obj-$object_mode"
  if MOCK_OBJECT_MODE="$object_mode" run_backup success "$d" "$l"; then
    fail "object mode $object_mode unexpectedly succeeded"
  fi
  assert_not_published "$d" "$l" "objects $object_mode"
done

# Root / missing backup account fails before any client runs.
for bad_user in root ROOT ''; do
  d="$TEST_ROOT/user-${bad_user:-empty}"; l="$TEST_ROOT/log-user-${bad_user:-empty}"
  if DB_USER_OVERRIDE="$bad_user" run_backup success "$d" "$l"; then
    fail "DB_USER '${bad_user:-<empty>}' unexpectedly succeeded"
  fi
  [[ ! -e "$l/mysql-args" && ! -e "$l/mysqldump-args" ]] || fail "a DB client ran for rejected DB_USER '${bad_user:-<empty>}'"
  assert_not_published "$d" "$l" "rejected DB_USER '${bad_user:-<empty>}'"
done

# Dump completeness failures.
for dump_mode in empty missing-end wrong-count create-view; do
  d="$TEST_ROOT/dump-$dump_mode"; l="$TEST_ROOT/log-dump-$dump_mode"
  if run_backup "$dump_mode" "$d" "$l"; then fail "dump mode $dump_mode unexpectedly succeeded"; fi
  assert_not_published "$d" "$l" "dump $dump_mode"
done

# Failing dump preserves exit code; child stderr (with password) is discarded.
PARTIAL_DIR="$TEST_ROOT/partial"; PARTIAL_LOG="$TEST_ROOT/log-partial"
PARTIAL_STATUS=0
if run_backup partial-failure "$PARTIAL_DIR" "$PARTIAL_LOG"; then fail 'failing dump command unexpectedly succeeded'; else PARTIAL_STATUS=$?; fi
[[ "$PARTIAL_STATUS" -eq 42 ]] || fail "dump exit status was not preserved (expected 42, got $PARTIAL_STATUS)"
grep -Fqx -- 'ERROR: mysqldump failed with exit code 42' "$PARTIAL_LOG/stderr" || fail 'dump failure status omitted its stage and exit code'
assert_not_published "$PARTIAL_DIR" "$PARTIAL_LOG" 'partial dump failure'

# Failed/empty encryption must fail closed and clean plaintext.
AGE_FAILURE_DIR="$TEST_ROOT/age-failure"; AGE_FAILURE_LOG="$TEST_ROOT/log-age-failure"
AGE_FAILURE_STATUS=0
if MOCK_AGE_MODE=partial-failure run_backup success "$AGE_FAILURE_DIR" "$AGE_FAILURE_LOG"; then fail 'failing age command unexpectedly succeeded'; else AGE_FAILURE_STATUS=$?; fi
[[ "$AGE_FAILURE_STATUS" -eq 43 ]] || fail "age exit status was not preserved (expected 43, got $AGE_FAILURE_STATUS)"
grep -Fqx -- 'ERROR: age encryption failed with exit code 43' "$AGE_FAILURE_LOG/stderr" || fail 'age failure status omitted its stage and exit code'
assert_not_published "$AGE_FAILURE_DIR" "$AGE_FAILURE_LOG" 'age partial failure'

AGE_EMPTY_DIR="$TEST_ROOT/age-empty"; AGE_EMPTY_LOG="$TEST_ROOT/log-age-empty"
if MOCK_AGE_MODE=empty run_backup success "$AGE_EMPTY_DIR" "$AGE_EMPTY_LOG"; then fail 'empty age output unexpectedly succeeded'; fi
assert_not_published "$AGE_EMPTY_DIR" "$AGE_EMPTY_LOG" 'age empty output'

# A pre-existing encrypted destination must remain byte-for-byte unchanged.
COLLISION_DIR="$TEST_ROOT/collision"; COLLISION_LOG="$TEST_ROOT/log-collision"
mkdir -p "$COLLISION_DIR" "$COLLISION_LOG"
COLLISION_FILE="$COLLISION_DIR/synthetic_test_db-20261120-120000.sql.age"
printf '%s\n' 'preserve existing synthetic encrypted file' > "$COLLISION_FILE"
if run_backup success "$COLLISION_DIR" "$COLLISION_LOG"; then fail 'existing destination was unexpectedly overwritten'; fi
[[ "$(cat "$COLLISION_FILE")" == 'preserve existing synthetic encrypted file' ]] || fail 'existing destination changed'
assert_no_temporary_files "$COLLISION_DIR"
ok 'collision destination preserved'

printf 'PASS: %d mock scenarios (synthetic mysql/mysqldump/age; not real MySQL)\n' "$PASS"
