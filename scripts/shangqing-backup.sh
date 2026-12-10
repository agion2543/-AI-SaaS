#!/usr/bin/env bash
# Encrypted backup with write-paused consistency (manifest v2).
# Pause = stop app + super_read_only barrier + re-verification; failsafe
# transient timer claims via state lock; manifest final name is commit point.
set -uo pipefail
umask 077
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
APP_DIR="${APP_DIR:-/opt/ai-saas}"; ENV_FILE="${ENV_FILE:-$APP_DIR/.env}"
BACKUP_DIR="${BACKUP_DIR:-/var/backups/shangqing}"
OPS_STATE_DIR="${OPS_STATE_DIR:-/var/lib/shangqing-ops}"
STATE_DIR="${FAILSAFE_STATE_DIR:-$OPS_STATE_DIR/failsafe}"
IDENTITY_FILE="${AGE_IDENTITY_FILE:-/root/.config/shangqing/backup-identity.txt}"
RECIPIENTS_FILE="${AGE_RECIPIENTS_FILE:-/root/.config/shangqing/backup-recipients.txt}"
RETENTION_DAYS="${BACKUP_RETENTION_DAYS:-14}"
APP_SERVICE="${APP_SERVICE:-saas-server}"
HEALTH_URL="${HEALTH_URL:-http://127.0.0.1/health}"
COMMON="${SHANGQING_BACKUP_COMMON:-$SCRIPT_DIR/shangqing-backup-common.py}"
FAILSAFE_SCRIPT="${FAILSAFE_SCRIPT:-$SCRIPT_DIR/shangqing-backup-failsafe.sh}"
PYTHON_BIN="${PYTHON_BIN:-python3}"; SYSTEMCTL_BIN="${SYSTEMCTL_BIN:-systemctl}"
SYSTEMD_RUN_BIN="${SYSTEMD_RUN_BIN:-systemd-run}"; MYSQL_BIN="${MYSQL_BIN:-mysql}"
MYSQL_ADMIN_USER="${MYSQL_ADMIN_USER:-root}"; AGE_BIN="${AGE_BIN:-age}"
AGE_KEYGEN_BIN="${AGE_KEYGEN_BIN:-age-keygen}"; CURL_BIN="${CURL_BIN:-curl}"
HARD_SECONDS="${BACKUP_PAUSE_HARD_SECONDS:-1800}"
SOFT_MARGIN="${BACKUP_PAUSE_SOFT_MARGIN_SECONDS:-300}"
PAUSE_WAIT_SECONDS="${BACKUP_PAUSE_WAIT_SECONDS:-30}"
WATCHDOG_SECONDS="${FAILSAFE_WATCHDOG_SECONDS:-60}"; MAX_WATCHDOG="${FAILSAFE_MAX_WATCHDOG:-180}"
PRECLAIM_MAX="${FAILSAFE_PRECLAIM_MAX:-5}"; RUNTIME_MAX="${FAILSAFE_RUNTIME_MAX_SECONDS:-300}"
PRECLAIM_LOCK_WAIT="${FAILSAFE_PRECLAIM_LOCK_WAIT_SECONDS:-5}"
LOCK_FILE="${BACKUP_RESTORE_LOCK_FILE:-$OPS_STATE_DIR/backup-restore.lock}"
STATE_LOCK="$STATE_DIR/state.lock"
fail() { echo "ERROR: $*" >&2; exit "${2:-1}"; }
log() { printf '%s shangqing-backup %s\n' "$(date -Is)" "$*"; }
alert() { log "ALERT $*"; local f="$OPS_STATE_DIR/backup-alert.log" sz; sz="$(stat -c %s "$f" 2>/dev/null || echo 0)"; [[ "$sz" =~ ^[0-9]+$ && ${#sz} -le 9 ]] || sz=0; sz=$((10#$sz)); if (( sz > 1048576 )); then mv -f "$f" "$f.1" 2>/dev/null || true; fi; printf '%s %s\n' "$(date -Is)" "$*" >> "$f" 2>/dev/null || true; chmod 600 "$f" 2>/dev/null || true; }
utc_now() { date -u +%Y-%m-%dT%H:%M:%SZ; }
if [[ "${SHANGQING_TEST_MODE:-}" != "1" && "$(id -u)" -ne 0 ]]; then fail "shangqing-backup must run as root" 2; fi
command -v "$PYTHON_BIN" >/dev/null || fail "python3 is required (no shell-parsing fallback)" 2
for bin in "$AGE_BIN" "$AGE_KEYGEN_BIN" mysqldump sha256sum flock "$SYSTEMCTL_BIN" "$SYSTEMD_RUN_BIN" "$MYSQL_BIN" "$CURL_BIN"; do
  command -v "$bin" >/dev/null || fail "missing required command: $bin" 2
done
# Unified decimal parsing (H-P1-1): length-capped, leading zeros stripped.
NORM_UINT=0
norm_uint() { local v="$1" def="$2" min="$3" max="$4"
  if [[ ! "$v" =~ ^[0-9]+$ || ${#v} -gt 9 ]]; then NORM_UINT="$def"; return 1; fi
  while [[ ${#v} -gt 1 && "$v" == 0* ]]; do v="${v#0}"; done
  v=$((10#$v)); (( v < min )) && v=$min; (( v > max )) && v=$max; NORM_UINT="$v"; return 0; }
numeric_invalid=0
norm_uint "$PRECLAIM_MAX" 5 1 20 || numeric_invalid=1; PRECLAIM_MAX="$NORM_UINT"
norm_uint "$PRECLAIM_LOCK_WAIT" 5 0 30 || numeric_invalid=1; PRECLAIM_LOCK_WAIT="$NORM_UINT"
norm_uint "$MAX_WATCHDOG" 180 0 180 || numeric_invalid=1; MAX_WATCHDOG="$NORM_UINT"
norm_uint "$WATCHDOG_SECONDS" 60 1 3600 || numeric_invalid=1; WATCHDOG_SECONDS="$NORM_UINT"
norm_uint "$RUNTIME_MAX" 300 60 900 || numeric_invalid=1; RUNTIME_MAX="$NORM_UINT"
norm_uint "$RETENTION_DAYS" 14 0 3650 || numeric_invalid=1; RETENTION_DAYS="$NORM_UINT"
norm_uint "$HARD_SECONDS" 1800 1 3600 || numeric_invalid=1; HARD_SECONDS="$NORM_UINT"
norm_uint "$SOFT_MARGIN" 300 0 3600 || numeric_invalid=1; SOFT_MARGIN="$NORM_UINT"
norm_uint "$PAUSE_WAIT_SECONDS" 30 0 3600 || numeric_invalid=1; PAUSE_WAIT_SECONDS="$NORM_UINT"
[[ $numeric_invalid -eq 0 ]] || fail "numeric config invalid" 2
if [[ "${SHANGQING_TEST_MODE:-}" != "1" ]]; then (( HARD_SECONDS >= 60 )) || fail "BACKUP_PAUSE_HARD_SECONDS must be 60..3600" 2; fi
[[ "$APP_SERVICE" =~ ^[A-Za-z0-9@._-]+$ ]] || fail "APP_SERVICE invalid" 2
[[ -r "$ENV_FILE" && -f "$COMMON" && -x "$FAILSAFE_SCRIPT" ]] || fail "required file missing or failsafe not executable" 2
install -d -m 700 "$BACKUP_DIR" "$OPS_STATE_DIR" "$STATE_DIR" "$(dirname "$IDENTITY_FILE")" || fail "cannot create state directories" 2
exec 9>"$LOCK_FILE"
if ! flock -n 9; then echo "ERROR: another backup/restore instance holds the lock" >&2; exit 2; fi
chmod 600 "$LOCK_FILE" 2>/dev/null || true
# P2-9 gate: residual staging (possible plaintext after SIGKILL) blocks any
# new backup until manual disposition per runbook; never auto-delete here.
for staging_path in "$BACKUP_DIR"/.staging-*; do
  [[ -e "$staging_path" || -L "$staging_path" ]] || continue
  alert "residual_staging_present path=$(basename "$staging_path") manual_review_required"
  fail "residual staging blocks new backup until manual disposition: $(basename "$staging_path")" 2
done
read_dsn() {
  local dsn; dsn="$(sed -n 's/^MYSQL_DSN=//p' "$ENV_FILE" | tail -n 1 | tr -d '"')"
  [[ "$dsn" =~ ^([^:]+):([^@]+)@tcp\(([^:]+):([0-9]+)\)/([^?]+) ]] || return 1
  DB_USER="${BASH_REMATCH[1]}"; DB_PASSWORD="${BASH_REMATCH[2]}"
  DB_HOST="${BASH_REMATCH[3]}"; DB_PORT="${BASH_REMATCH[4]}"; DB_NAME="${BASH_REMATCH[5]}"
}
# The caller never consumes an inherited MYSQL_PWD: capture_expectations
# sets it explicitly per child. Drop any stale value so no child (admin
# mysql, age, curl, ...) can inherit it.
unset MYSQL_PWD
read_dsn || fail "MYSQL_DSN format is not supported" 2
# If DB_PASSWORD arrived exported from the parent, the DSN assignment above
# keeps its export attribute and every child would inherit the password.
# Remove the export attribute; children that need it get it explicitly.
export -n DB_PASSWORD
if [[ ! -s "$IDENTITY_FILE" ]]; then
  "$AGE_KEYGEN_BIN" -o "$IDENTITY_FILE" >/dev/null 2>&1 || fail "age identity creation failed"
  chmod 600 "$IDENTITY_FILE"; echo "Created trial backup identity; copy it offline before relying on backups."
fi
"$AGE_KEYGEN_BIN" -y "$IDENTITY_FILE" > "$RECIPIENTS_FILE.tmp" 9>&- || fail "cannot derive age recipient"
chmod 600 "$RECIPIENTS_FILE.tmp"; mv "$RECIPIENTS_FILE.tmp" "$RECIPIENTS_FILE"
# P1-7 gate: any non-terminal prior batch (incl. failsafe takeover / recovery
# failed with a pending retry) blocks a new pause, so an old helper can never
# break this batch's barrier. Manual review required; never auto-cleared.
for state_path in "$STATE_DIR"/*.state; do
  [[ -e "$state_path" ]] || continue
  phase="$(sed -n 's/^phase=//p' "$state_path" | head -n 1)"
  case "$phase" in ARMING|ARMED|PAUSED|STAGED|RESTORING|COMPLETING|FAILSAFE_TAKEOVER|RECOVERY_FAILED)
    alert "residual_nonterminal_batch state=$(basename "$state_path") phase=$phase manual_review_required"
    fail "prior non-terminal backup batch blocks new pause: $(basename "$state_path") phase=$phase" 2;;
  esac
done
mysql_admin() { "$MYSQL_BIN" -u "$MYSQL_ADMIN_USER" --batch --skip-column-names --binary-mode --local-infile=0 "$@" 9>&-; }
app_active=0; "$SYSTEMCTL_BIN" is-active --quiet "$APP_SERVICE" 9>&- 2>/dev/null && app_active=1
orig_ro="$(mysql_admin -e 'SELECT @@global.super_read_only;' 2>/dev/null | tr -d '[:space:]')"
[[ "$orig_ro" == "0" || "$orig_ro" == "1" ]] || fail "cannot read super_read_only state" 2
[[ $app_active -eq 1 ]] || fail "app service is not active before backup; refusing to claim another operator's stop"
[[ "$orig_ro" == "0" ]] || fail "super_read_only is already ON before backup; refusing to claim it"
orig_invocation="$("$SYSTEMCTL_BIN" show -p InvocationID --value "$APP_SERVICE" 9>&- 2>/dev/null || true)"
BATCH_ID="$(date -u +%Y%m%d-%H%M%S)-$(od -An -N4 -tx1 /dev/urandom | tr -d ' \n')"
NONCE="$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')"
STATE_FILE="$STATE_DIR/$BATCH_ID.state"; STAGING_DIR="$BACKUP_DIR/.staging-$BATCH_ID"
TIMER_UNIT="shangqing-backup-failsafe-$BATCH_ID.timer"
SERVICE_UNIT="shangqing-backup-failsafe-$BATCH_ID.service"
DEADLINE_EPOCH=$(( $(date +%s) + HARD_SECONDS )); SOFT_DEADLINE_EPOCH=$(( DEADLINE_EPOCH - SOFT_MARGIN ))
intent_stop=0; intent_ro=0; recovered=0; claimed=0; published=0; timer_armed=0
state_transition() { local from="$1" to="$2"; shift 2; local args=(state-transition --state "$STATE_FILE" --lock "$STATE_LOCK" --nonce "$NONCE" --from "$from" --to "$to"); local kv; for kv in "$@"; do args+=(--set "$kv"); done; "$PYTHON_BIN" "$COMMON" "${args[@]}" 9>&- >/dev/null; }
state_update() { local from="$1"; shift; local args=(state-update --state "$STATE_FILE" --lock "$STATE_LOCK" --nonce "$NONCE" --from "$from"); local kv; for kv in "$@"; do args+=(--set "$kv"); done; "$PYTHON_BIN" "$COMMON" "${args[@]}" 9>&- >/dev/null; }
state_phase() { "$PYTHON_BIN" "$COMMON" state-read --state "$STATE_FILE" --lock "$STATE_LOCK" 9>&- 2>/dev/null | sed -n 's/^phase=//p' | head -n 1; }
recover_service() {
  local ok=1 current_ro healthy i
  if [[ $intent_ro -eq 1 ]]; then
    current_ro="$(mysql_admin -e 'SELECT @@global.super_read_only;' 2>/dev/null | tr -d '[:space:]')"
    if [[ "$current_ro" == "1" ]]; then
      mysql_admin -e 'SET GLOBAL super_read_only=OFF;' >/dev/null 2>&1 || ok=0
      current_ro="$(mysql_admin -e 'SELECT @@global.super_read_only;' 2>/dev/null | tr -d '[:space:]')"
      [[ "$current_ro" == "0" ]] || ok=0
    elif [[ "$current_ro" != "0" ]]; then ok=0; fi
  fi
  if [[ $intent_stop -eq 1 ]]; then
    "$SYSTEMCTL_BIN" is-active --quiet "$APP_SERVICE" 9>&- 2>/dev/null || "$SYSTEMCTL_BIN" start "$APP_SERVICE" 9>&- >/dev/null 2>&1 || ok=0
    "$SYSTEMCTL_BIN" is-active --quiet "$APP_SERVICE" 9>&- 2>/dev/null || ok=0
    if [[ $ok -eq 1 ]]; then
      healthy=0
      for i in 1 2 3 4 5 6 7 8 9 10; do
        "$CURL_BIN" -fsS --max-time 5 "$HEALTH_URL" 9>&- >/dev/null 2>&1 && { healthy=1; break; }
        sleep "${HEALTH_RETRY_SLEEP:-2}"
      done
      [[ $healthy -eq 1 ]] || ok=0
    fi
  fi
  [[ $ok -eq 1 ]] && recovered=1
  return $((1 - ok))
}
on_exit() {
  local rc=$?; trap - EXIT INT TERM
  rm -f -- "$STAGING_DIR/uploads.tar" "$STAGING_DIR"/.tmp-* "$STAGING_DIR"/.*.tmp 2>/dev/null || true
  [[ $published -eq 1 ]] && exit "$rc"
  if [[ $claimed -eq 1 ]]; then alert "batch=$BATCH_ID claimed_but_unpublished rc=$rc manual_review_required"; exit "$rc"; fi
  if [[ $intent_stop -eq 1 || $intent_ro -eq 1 ]]; then
    if [[ $recovered -eq 0 ]]; then
      if recover_service; then log "batch=$BATCH_ID service_recovered_after_failure"
      else alert "batch=$BATCH_ID recovery_failed timer_left_armed_for_takeover"; exit 1; fi
    fi
    if state_transition "ARMING,ARMED,PAUSED,STAGED,RESTORING" "FAILED" "result=failed" "updated_at=$(utc_now)"; then
      [[ $timer_armed -eq 1 ]] && "$SYSTEMCTL_BIN" stop "$TIMER_UNIT" 9>&- >/dev/null 2>&1 || true
    elif state_transition "FAILSAFE_TAKEOVER,RECOVERY_FAILED" "FAILED" "result=failsafe_takeover" "recovery_done=true" "updated_at=$(utc_now)"; then
      # Service verified recovered above; terminalise so the helper watchdog
      # and the next-batch gate see a finished (unpublished) batch.
      alert "batch=$BATCH_ID failsafe_takeover batch_not_published service_recovered"
      [[ $timer_armed -eq 1 ]] && "$SYSTEMCTL_BIN" stop "$TIMER_UNIT" 9>&- >/dev/null 2>&1 || true
    else alert "batch=$BATCH_ID failsafe_takeover batch_not_published"; fi
  elif [[ $timer_armed -eq 1 ]]; then
    state_transition "ARMING,ARMED" "FAILED" "result=failed" "updated_at=$(utc_now)" || true
    "$SYSTEMCTL_BIN" stop "$TIMER_UNIT" 9>&- >/dev/null 2>&1 || true
  fi
  exit "$rc"
}
trap on_exit EXIT; trap 'exit 130' INT; trap 'exit 143' TERM
backup_starttime="$(awk '{print $22}' "/proc/$$/stat" 2>/dev/null || true)"
[[ "$backup_starttime" =~ ^[0-9]+$ ]] || fail "cannot read own process starttime; failsafe could not verify liveness" 2
"$PYTHON_BIN" "$COMMON" state-create --state "$STATE_FILE" --lock "$STATE_LOCK" --gate-dir "$STATE_DIR" \
  --set "batch_id=$BATCH_ID" --set "nonce=$NONCE" --set "phase=ARMING" \
  --set "orig_app_active=active" --set "orig_super_read_only=off" \
  --set "intent_stop_app=false" --set "intent_set_read_only=false" \
  --set "app_service=$APP_SERVICE" --set "health_url=$HEALTH_URL" \
  --set "deadline_epoch=$DEADLINE_EPOCH" --set "retry_count=0" \
  --set "backup_pid=$$" --set "backup_starttime=$backup_starttime" \
  --set "watchdog_count=0" --set "watchdog_arm_failed=false" \
  --set "updated_at=$(utc_now)" 9>&- >/dev/null || fail "cannot create failsafe state"
run_env=(--setenv="OPS_STATE_DIR=$OPS_STATE_DIR" --setenv="FAILSAFE_STATE_DIR=$STATE_DIR" --setenv="MYSQL_ADMIN_USER=$MYSQL_ADMIN_USER"
  --setenv="PATH=$PATH" --setenv="SYSTEMCTL_BIN=$SYSTEMCTL_BIN" --setenv="MYSQL_BIN=$MYSQL_BIN"
  --setenv="CURL_BIN=$CURL_BIN" --setenv="SYSTEMD_RUN_BIN=$SYSTEMD_RUN_BIN" --setenv="PYTHON_BIN=$PYTHON_BIN"
  --setenv="FAILSAFE_SCRIPT=$FAILSAFE_SCRIPT" --setenv="SHANGQING_BACKUP_COMMON=$COMMON"
  --setenv="HEALTH_RETRY_SLEEP=${HEALTH_RETRY_SLEEP:-2}" \
  --setenv="FAILSAFE_WATCHDOG_SECONDS=$WATCHDOG_SECONDS" \
  --setenv="FAILSAFE_MAX_WATCHDOG=$MAX_WATCHDOG" \
  --setenv="FAILSAFE_PRECLAIM_MAX=$PRECLAIM_MAX" --setenv="FAILSAFE_PRECLAIM_LOCK_WAIT_SECONDS=$PRECLAIM_LOCK_WAIT" \
  --setenv="FAILSAFE_RUNTIME_MAX_SECONDS=$RUNTIME_MAX" \
  --setenv="FAILSAFE_OWN_TIMER=$TIMER_UNIT")
[[ "${SHANGQING_TEST_MODE:-}" == "1" ]] && run_env+=(--setenv="SHANGQING_TEST_MODE=1")
# Exec wrapper lives in the unit definition: if the helper script is later
# deleted/unreadable it still consumes the bounded preclaim budget and stops
# its own timer. RuntimeMaxSec bounds a hung helper (Type=simple, so
# TimeoutStartSec would not); KillMode kills the whole cgroup incl. children.
EXEC_WRAPPER='script=$1; batch=$2; nonce=$3
if [ -s "$script" ] && [ -r "$script" ] && /bin/bash -n "$script" 2>/dev/null; then exec /bin/bash "$script" "$batch" "$nonce"; fi
dir=${FAILSAFE_STATE_DIR:-/var/lib/shangqing-ops/failsafe}
ops=${OPS_STATE_DIR:-$(dirname "$dir")}
kind=manual; case "$FAILSAFE_OWN_TIMER" in *-watchdog*.timer) kind="watchdog${FAILSAFE_OWN_TIMER##*-watchdog}"; kind="${kind%.timer}";; *.timer) kind=initial;; esac
norm() { v=$1; case "$v" in *[!0-9]*|"") echo "$2"; return;; esac; while [ ${#v} -gt 1 ]; do case "$v" in 0*) v=${v#0};; *) break;; esac; done; if [ ${#v} -gt 6 ]; then echo 999999; else echo "$v"; fi; }
max=$(norm "${FAILSAFE_PRECLAIM_MAX:-5}" 5); [ "$max" -lt 1 ] && max=1; [ "$max" -gt 20 ] && max=20
mkdir -p "$dir" "$ops" 2>/dev/null
stop_own() { [ -n "$FAILSAFE_OWN_TIMER" ] && "${SYSTEMCTL_BIN:-systemctl}" stop "$FAILSAFE_OWN_TIMER" >/dev/null 2>&1; }
if [ ! -e "$dir/$batch.manual-review" ] || [ -f "$dir/$batch.manual-review" ]; then printf "batch_id=%s
reason=exec_failed
phase=unknown
rc=127
own_timer=%s
" "$batch" "${FAILSAFE_OWN_TIMER:-unknown}" > "$dir/$batch.manual-review.tmp.$$" 2>/dev/null && mv -f "$dir/$batch.manual-review.tmp.$$" "$dir/$batch.manual-review" 2>/dev/null; fi
if [ ! -e "$ops/backup-failsafe-status" ] || [ -f "$ops/backup-failsafe-status" ]; then printf "status=manual_review
reason=exec_failed
phase=unknown
batch_id=%s
" "$batch" > "$ops/backup-failsafe-status.tmp.$$" 2>/dev/null && mv -f "$ops/backup-failsafe-status.tmp.$$" "$ops/backup-failsafe-status" 2>/dev/null; fi
if ! command -v flock >/dev/null 2>&1; then stop_own; exit 127; fi
exec 9>"$dir/$batch.preclaim.lock" || { stop_own; exit 127; }
wait_s=$(norm "${FAILSAFE_PRECLAIM_LOCK_WAIT_SECONDS:-5}" 5); [ "$wait_s" -gt 30 ] && wait_s=30
if ! flock -w "$wait_s" 9; then stop_own; exit 127; fi
hash=$(printf %s "$nonce" | sha256sum 2>/dev/null | cut -c1-12)
file="$dir/$batch.preclaim-$kind-$hash.count"; count=0
if [ -e "$file" ] && [ ! -f "$file" ]; then stop_own; exit 127; fi
if [ -f "$file" ]; then while IFS= read -r line; do case "$line" in count=*) count=${line#count=};; esac; done < "$file"; count=$(norm "$count" invalid); if [ "$count" = invalid ]; then stop_own; exit 127; fi; fi
count=$((count+1))
if ! printf "count=%s
reason=exec_failed
" "$count" > "$file.tmp.$$" 2>/dev/null || ! mv -f "$file.tmp.$$" "$file" 2>/dev/null; then stop_own; exit 127; fi
flock -u 9; exec 9>&-
if [ "$count" -ge "$max" ]; then stop_own; fi
exit 127'
"$SYSTEMD_RUN_BIN" --unit="shangqing-backup-failsafe-$BATCH_ID" --on-active="${HARD_SECONDS}s" \
  --timer-property=AccuracySec=1s --timer-property=RemainAfterElapse=yes \
  --timer-property="OnUnitActiveSec=${WATCHDOG_SECONDS}s" \
  --property="RuntimeMaxSec=${RUNTIME_MAX}s" --property=TimeoutStopSec=30s \
  --property=KillMode=control-group --property=User=root "${run_env[@]}" \
  /bin/bash -c "$EXEC_WRAPPER" sh "$FAILSAFE_SCRIPT" "$BATCH_ID" "$NONCE" 9>&- >/dev/null 2>&1 || fail "cannot arm failsafe timer; not entering pause"
timer_armed=1
timer_state="$("$SYSTEMCTL_BIN" show -p ActiveState --value "$TIMER_UNIT" 9>&- 2>/dev/null || true)"
[[ "$timer_state" == "waiting" || "$timer_state" == "active" ]] || fail "failsafe timer not waiting after arm"
state_transition "ARMING" "ARMED" "updated_at=$(utc_now)" || fail "state transition to ARMED failed"
pause_started_at="$(utc_now)"
state_update "ARMED" "intent_stop_app=true" || fail "cannot record stop intent"; intent_stop=1
[[ "$(state_phase)" == "ARMED" ]] || fail "failsafe takeover before stop; not stopping app"
"$SYSTEMCTL_BIN" stop "$APP_SERVICE" 9>&- >/dev/null 2>&1 || fail "cannot stop app service"
"$SYSTEMCTL_BIN" is-active --quiet "$APP_SERVICE" 9>&- 2>/dev/null && fail "app service still active after stop"
waited=0
while :; do
  counts="$(mysql_admin -e "SELECT (SELECT COUNT(*) FROM information_schema.PROCESSLIST WHERE ID<>CONNECTION_ID() AND USER NOT IN ('system user','event_scheduler')), (SELECT COUNT(*) FROM information_schema.INNODB_TRX), (SELECT COUNT(*) FROM performance_schema.metadata_locks WHERE LOCK_STATUS='PENDING');" 2>/dev/null)"
  read -r other_conn active_trx pending_locks <<< "${counts//$'\t'/ }"
  [[ "${other_conn:-x}" == "0" && "${active_trx:-x}" == "0" && "${pending_locks:-x}" == "0" ]] && break
  (( waited >= PAUSE_WAIT_SECONDS )) && fail "unknown db connections/transactions persist; aborting pause"
  sleep 2; waited=$((waited + 2))
done
state_update "ARMED" "intent_set_read_only=true" || fail "cannot record read-only intent"; intent_ro=1
[[ "$(state_phase)" == "ARMED" ]] || fail "failsafe takeover before read-only; not enabling barrier"
mysql_admin -e 'SET GLOBAL super_read_only=ON;' >/dev/null 2>&1 || fail "cannot enable super_read_only; not claiming write_paused"
[[ "$(mysql_admin -e 'SELECT @@global.super_read_only;' 2>/dev/null | tr -d '[:space:]')" == "1" ]] || fail "super_read_only did not verify ON"
state_transition "ARMED" "PAUSED" "updated_at=$(utc_now)" || fail "state transition to PAUSED failed"
log "batch=$BATCH_ID write_paused orig_invocation=${orig_invocation:-unknown}"
check_paused() {
  (( $(date +%s) >= SOFT_DEADLINE_EPOCH )) && fail "soft pause deadline reached at $1; aborting capture"
  "$SYSTEMCTL_BIN" is-active --quiet "$APP_SERVICE" 9>&- 2>/dev/null && fail "app became active during pause at $1; batch void"
  [[ "$(mysql_admin -e 'SELECT @@global.super_read_only;' 2>/dev/null | tr -d '[:space:]')" == "1" ]] || fail "super_read_only lost during pause at $1; batch void"
  [[ "$(state_phase)" == "PAUSED" ]] || fail "failsafe state changed during pause at $1"
}
# Expectation-capture mysql child credential isolation (M2-2 caller fix):
# with a password it receives it only via MYSQL_PWD and DB_PASSWORD is
# removed from its environment; without one, neither variable is inherited
# (no stale parent MYSQL_PWD/DB_PASSWORD can be picked up).
run_capture_mysql() {
  if [[ -n "$DB_PASSWORD" ]]; then
    env -u DB_PASSWORD MYSQL_PWD="$DB_PASSWORD" "$MYSQL_BIN" -h "$DB_HOST" -P "$DB_PORT" -u "$DB_USER" --batch --skip-column-names --binary-mode --local-infile=0 "$DB_NAME" 9>&-
  else
    env -u DB_PASSWORD -u MYSQL_PWD "$MYSQL_BIN" -h "$DB_HOST" -P "$DB_PORT" -u "$DB_USER" --batch --skip-column-names --binary-mode --local-infile=0 "$DB_NAME" 9>&-
  fi
}
capture_expectations() {
  "$PYTHON_BIN" "$COMMON" expectation-sql 9>&- > "$STAGING_DIR/.tmp-exp.sql" || return 1
  run_capture_mysql < "$STAGING_DIR/.tmp-exp.sql" > "$STAGING_DIR/.tmp-exp.tsv" || return 1
  "$PYTHON_BIN" "$COMMON" summarize-expectations 9>&- < "$STAGING_DIR/.tmp-exp.tsv" > "$1" || return 1
  rm -f -- "$STAGING_DIR/.tmp-exp.sql" "$STAGING_DIR/.tmp-exp.tsv"
}
exp_get() { sed -n "s/^$2=//p" "$1" | head -n 1; }
validate_expectations() {
  [[ "$(exp_get "$1" schema_non_applied_count)" == "0" ]] || fail "schema ledger has non-applied rows; aborting"
  [[ "$(exp_get "$1" schema_applied_count)" =~ ^[1-9][0-9]*$ ]] || fail "schema applied count is zero"
  [[ "$(exp_get "$1" object_views)" == "0" && "$(exp_get "$1" object_routines)" == "0" && "$(exp_get "$1" object_events)" == "0" ]] || fail "views/routines/events present outside backup scope"
}
install -d -m 700 "$STAGING_DIR" || fail "cannot create staging directory"
check_paused "expectations-1"
capture_expectations "$STAGING_DIR/expectations-1.txt" || fail "expectation capture 1 failed"
validate_expectations "$STAGING_DIR/expectations-1.txt"; database_snapshot_at="$(utc_now)"
check_paused "dump"
dump_output="$(DB_NAME="$DB_NAME" DB_USER="$DB_USER" DB_PASSWORD="$DB_PASSWORD" DB_HOST="$DB_HOST" DB_PORT="$DB_PORT" \
  BACKUP_DIR="$STAGING_DIR" BACKUP_BASENAME="database-$BATCH_ID.sql.age" \
  AGE_RECIPIENTS_FILE="$RECIPIENTS_FILE" AGE_BIN="$AGE_BIN" bash "$SCRIPT_DIR/backup-mysql.sh" 9>&-)" || fail "database dump/encryption failed"
printf '%s\n' "$dump_output"
db_cipher="$STAGING_DIR/database-$BATCH_ID.sql.age"; [[ -s "$db_cipher" ]] || fail "database ciphertext missing in staging"
sha256sum "$db_cipher" | awk -v n="database-$BATCH_ID.sql.age" '{print $1"  "n}' > "$db_cipher.sha256"; chmod 600 "$db_cipher" "$db_cipher.sha256"
check_paused "uploads"; mkdir -p "$APP_DIR/uploads"
uploads_inventory="$("$PYTHON_BIN" "$COMMON" create-uploads-tar "$APP_DIR/uploads" "$STAGING_DIR/uploads.tar" 9>&-)" || fail "uploads tar creation/inventory failed"
uploads_archived_at="$(utc_now)"; uploads_cipher="$STAGING_DIR/uploads-$BATCH_ID.tar.age"
"$AGE_BIN" -R "$RECIPIENTS_FILE" "$STAGING_DIR/uploads.tar" 9>&- > "$STAGING_DIR/.tmp-uploads.age" || fail "uploads encryption failed"
[[ -s "$STAGING_DIR/.tmp-uploads.age" ]] || fail "uploads ciphertext empty"
mv "$STAGING_DIR/.tmp-uploads.age" "$uploads_cipher"; rm -f -- "$STAGING_DIR/uploads.tar"
sha256sum "$uploads_cipher" | awk -v n="uploads-$BATCH_ID.tar.age" '{print $1"  "n}' > "$uploads_cipher.sha256"; chmod 600 "$uploads_cipher" "$uploads_cipher.sha256"
check_paused "expectations-2"
capture_expectations "$STAGING_DIR/expectations-2.txt" || fail "expectation capture 2 failed"
unset DB_PASSWORD
validate_expectations "$STAGING_DIR/expectations-2.txt"
cmp -s "$STAGING_DIR/expectations-1.txt" "$STAGING_DIR/expectations-2.txt" || fail "expectations changed inside pause window; batch void"
EXP="$STAGING_DIR/expectations-2.txt"
inv_get() { printf '%s\n' "$uploads_inventory" | sed -n "s/^$1=//p" | head -n 1; }
manifest_staged="$STAGING_DIR/backup-manifest-$BATCH_ID.txt"
{
  printf 'format=shangqing-backup-manifest-v2\nbatch_id=%s\ncreated_at=%s\nconsistency=write_paused\n' "$BATCH_ID" "$(utc_now)"
  printf 'pause_started_at=%s\npause_ended_at=%s\ndatabase_snapshot_at=%s\nuploads_archived_at=%s\n' "$pause_started_at" "$(utc_now)" "$database_snapshot_at" "$uploads_archived_at"
  printf 'database_backup=database-%s.sql.age\ndatabase_backup_bytes=%s\ndatabase_backup_sha256=%s\n' "$BATCH_ID" "$(stat -c %s "$db_cipher")" "$(cut -d' ' -f1 "$db_cipher.sha256")"
  printf 'uploads_backup=uploads-%s.tar.age\nuploads_backup_bytes=%s\nuploads_backup_sha256=%s\n' "$BATCH_ID" "$(stat -c %s "$uploads_cipher")" "$(cut -d' ' -f1 "$uploads_cipher.sha256")"
  for key in schema_ledger_count schema_applied_count schema_non_applied_count schema_ledger_digest schema_table_inventory_sha256 schema_trigger_inventory_sha256 table_count; do printf '%s=%s\n' "$key" "$(exp_get "$EXP" "$key")"; done
  grep -E '^(rows_|cross_)' "$EXP"
  for key in uploads_file_count uploads_entry_count uploads_total_bytes uploads_inventory_sha256; do printf '%s=%s\n' "$key" "$(inv_get "$key")"; done
  printf 'retention_days=%s\n' "$RETENTION_DAYS"
  printf 'off_machine_custody=copy_ciphertext_and_manifest_off_machine_record_manifest_sha256_separately\n'
  printf 'age_identity=store_separately_offline_never_with_backup\n'
} > "$manifest_staged"
chmod 600 "$manifest_staged"
"$PYTHON_BIN" "$COMMON" parse-manifest "$manifest_staged" 9>&- >/dev/null || fail "staged manifest failed self-validation"
"$PYTHON_BIN" "$COMMON" fsync "$db_cipher" "$uploads_cipher" "$manifest_staged" "$STAGING_DIR" 9>&- || fail "staging fsync failed"
state_transition "PAUSED" "STAGED" "updated_at=$(utc_now)" || fail "state transition to STAGED failed"
state_transition "STAGED" "RESTORING" "updated_at=$(utc_now)" || fail "state transition to RESTORING failed"
if ! recover_service; then alert "batch=$BATCH_ID normal_recovery_failed timer_left_armed batch_not_published"; exit 1; fi
if ! state_transition "RESTORING,STAGED" "COMPLETING" "updated_at=$(utc_now)"; then alert "batch=$BATCH_ID failsafe_takeover batch_not_published"; exit 1; fi
claimed=1; log "batch=$BATCH_ID completion_claimed service_recovered"
cancel_confirmed=0
for attempt in 1 2 3; do
  "$SYSTEMCTL_BIN" stop "$TIMER_UNIT" 9>&- >/dev/null 2>&1 || true
  ok=1
  for unit in "$TIMER_UNIT" "$SERVICE_UNIT"; do
    show_out="$("$SYSTEMCTL_BIN" show -p LoadState -p ActiveState "$unit" 9>&- 2>/dev/null)" || { ok=0; break; }
    load_state="$(printf '%s\n' "$show_out" | sed -n 's/^LoadState=//p')"
    active_state="$(printf '%s\n' "$show_out" | sed -n 's/^ActiveState=//p')"
    [[ "$load_state" == "not-found" ]] && continue
    case "$active_state" in inactive|failed) ;; *) ok=0;; esac
  done
  [[ $ok -eq 1 && "$(state_phase)" == "COMPLETING" ]] && { cancel_confirmed=1; break; }
  sleep "${HEALTH_RETRY_SLEEP:-2}"
done
[[ $cancel_confirmed -eq 1 ]] || { alert "batch=$BATCH_ID timer_cancel_unconfirmed batch_not_published manual_review_required"; exit 1; }
for name in "database-$BATCH_ID.sql.age" "database-$BATCH_ID.sql.age.sha256" "uploads-$BATCH_ID.tar.age" "uploads-$BATCH_ID.tar.age.sha256"; do
  "$PYTHON_BIN" "$COMMON" publish-link "$STAGING_DIR/$name" "$BACKUP_DIR/$name" 9>&- || fail "publish failed for $name"
  chmod 600 "$BACKUP_DIR/$name"
done
"$PYTHON_BIN" "$COMMON" publish-link "$manifest_staged" "$BACKUP_DIR/backup-manifest-$BATCH_ID.txt" 9>&- || fail "manifest publish failed"
chmod 600 "$BACKUP_DIR/backup-manifest-$BATCH_ID.txt"; published=1
manifest_sha="$(sha256sum "$BACKUP_DIR/backup-manifest-$BATCH_ID.txt" | cut -d' ' -f1)"
log "batch=$BATCH_ID manifest_published manifest_sha256=$manifest_sha record_off_machine_separately"
latest_ok=1
"$PYTHON_BIN" "$COMMON" replace-link "$BACKUP_DIR/backup-manifest-$BATCH_ID.txt" "$BACKUP_DIR/backup-manifest-latest.txt" 9>&- || latest_ok=0
chmod 600 "$BACKUP_DIR/backup-manifest-latest.txt" 2>/dev/null || true
state_transition "COMPLETING" "PUBLISHED" "result=published" "updated_at=$(utc_now)" || alert "batch=$BATCH_ID published_but_state_record_failed manual_review_required"
rm -rf -- "$STAGING_DIR"
referenced="$(grep -h -E '^(database_backup|uploads_backup)=' "$BACKUP_DIR"/backup-manifest-*.txt 2>/dev/null | cut -d= -f2 | sort -u || true)"
while IFS= read -r old_manifest; do
  [[ -n "$old_manifest" ]] || continue
  base="$(basename "$old_manifest")"
  [[ "$base" == "backup-manifest-latest.txt" || "$base" == "backup-manifest-$BATCH_ID.txt" ]] && continue
  old_batch="${base#backup-manifest-}"; old_batch="${old_batch%.txt}"
  if [[ -f "$STATE_DIR/$old_batch.state" ]]; then
    old_phase="$(sed -n 's/^phase=//p' "$STATE_DIR/$old_batch.state" | head -n 1)"
    case "$old_phase" in ARMING|ARMED|PAUSED|STAGED|RESTORING|COMPLETING) continue;; esac
  fi
  rm -f -- "$old_manifest" "$BACKUP_DIR/database-$old_batch.sql.age" "$BACKUP_DIR/database-$old_batch.sql.age.sha256" "$BACKUP_DIR/uploads-$old_batch.tar.age" "$BACKUP_DIR/uploads-$old_batch.tar.age.sha256"
done < <(find "$BACKUP_DIR" -maxdepth 1 -type f -name 'backup-manifest-*.txt' -mtime +"$RETENTION_DAYS" -print)
while IFS= read -r old_file; do
  [[ -n "$old_file" ]] || continue
  name="$(basename "$old_file")"
  printf '%s\n' "$referenced" | grep -qx "$name" && continue
  [[ "$name" == "database-$BATCH_ID.sql.age" || "$name" == "uploads-$BATCH_ID.tar.age" ]] && continue
  rm -f -- "$old_file" "$old_file.sha256"
done < <(find "$BACKUP_DIR" -maxdepth 1 -type f \( -name '*.sql.age' -o -name 'uploads-*.tar.age' \) -mtime +"$RETENTION_DAYS" -print)
[[ $latest_ok -eq 1 ]] || { alert "batch=$BATCH_ID latest_update_failed batch_published repair_on_next_run"; exit 1; }
echo "Encrypted backup published: batch=$BATCH_ID manifest=$BACKUP_DIR/backup-manifest-$BATCH_ID.txt"
echo "Record manifest_sha256=$manifest_sha off-machine, separately from the backup files."
