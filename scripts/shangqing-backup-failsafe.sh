#!/usr/bin/env bash
# Failsafe helper: invoked by the transient timer armed by shangqing-backup.sh.
# Claims the batch in the state lock (FAILSAFE_TAKEOVER) before recovering, so a
# taken-over batch can never be published. Recovery is idempotent and only
# undoes what this batch intended (intent flags + original state). It never
# takes the global backup/restore lock and never prints credentials.
set -uo pipefail
umask 077

BATCH_ID="${1:-}"
NONCE="${2:-}"
SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd -P)"
COMMON="${SHANGQING_BACKUP_COMMON:-$SCRIPT_DIR/shangqing-backup-common.py}"
PYTHON_BIN="${PYTHON_BIN:-python3}"
OPS_STATE_DIR="${OPS_STATE_DIR:-/var/lib/shangqing-ops}"
STATE_DIR="${FAILSAFE_STATE_DIR:-$OPS_STATE_DIR/failsafe}"
STATE_FILE="$STATE_DIR/$BATCH_ID.state"
STATE_LOCK="$STATE_DIR/state.lock"
SYSTEMCTL_BIN="${SYSTEMCTL_BIN:-systemctl}"
MYSQL_BIN="${MYSQL_BIN:-mysql}"
MYSQL_ADMIN_USER="${MYSQL_ADMIN_USER:-root}"
CURL_BIN="${CURL_BIN:-curl}"
SYSTEMD_RUN_BIN="${SYSTEMD_RUN_BIN:-systemd-run}"
FAILSAFE_SCRIPT="${FAILSAFE_SCRIPT:-$SCRIPT_DIR/shangqing-backup-failsafe.sh}"
MAX_RETRIES=3
WATCHDOG_SECONDS="${FAILSAFE_WATCHDOG_SECONDS:-60}"
MAX_WATCHDOG="${FAILSAFE_MAX_WATCHDOG:-180}"
[[ "$WATCHDOG_SECONDS" =~ ^[0-9]+$ && "$MAX_WATCHDOG" =~ ^[0-9]+$ ]] || { echo "watchdog config invalid" >&2; exit 2; }

log() { printf '%s shangqing-backup-failsafe batch=%s %s\n' "$(date -Is)" "$BATCH_ID" "$*"; }
alert() {
  log "ALERT $*"
  install -d -m 700 "$OPS_STATE_DIR" 2>/dev/null || true
  printf '%s batch=%s %s\n' "$(date -Is)" "$BATCH_ID" "$*" >> "$OPS_STATE_DIR/backup-failsafe-alert.log" 2>/dev/null || true
  chmod 600 "$OPS_STATE_DIR/backup-failsafe-alert.log" 2>/dev/null || true
}

if [[ ! "$BATCH_ID" =~ ^[A-Za-z0-9][A-Za-z0-9-]{7,63}$ || ! "$NONCE" =~ ^[0-9a-f]{32}$ ]]; then
  echo "usage: shangqing-backup-failsafe.sh <batch_id> <nonce>" >&2
  exit 2
fi
if [[ "${SHANGQING_TEST_MODE:-}" != "1" && "$(id -u)" -ne 0 ]]; then
  echo "shangqing-backup-failsafe must run as root" >&2
  exit 2
fi
command -v "$PYTHON_BIN" >/dev/null || { alert "python3_missing cannot_claim"; exit 2; }

state_get() { # key -> value (locked read via common)
  "$PYTHON_BIN" "$COMMON" state-read --state "$STATE_FILE" --lock "$STATE_LOCK" 2>/dev/null \
    | sed -n "s/^$1=//p" | head -n 1
}

backup_alive() {
  # Tri-state: 0 = confirmed alive (pid + starttime match),
  # 1 = confirmed dead (no such pid, or pid reused with other starttime),
  # 2 = unknown (pid/starttime unreadable) -> callers fail closed and
  # never terminalise on unknown.
  local pid start current
  pid="$(state_get backup_pid)"; start="$(state_get backup_starttime)"
  [[ "$pid" =~ ^[0-9]+$ ]] || return 2
  [[ -d "/proc/$pid" ]] || return 1
  [[ "$start" =~ ^[0-9]+$ ]] || return 2
  current="$(awk '{print $22}' "/proc/$pid/stat" 2>/dev/null)"
  [[ "$current" =~ ^[0-9]+$ ]] || return 2
  [[ "$current" == "$start" ]] && return 0
  return 1
}
guard_recovery() {
  # Locked recheck: own phase still takeover AND no other active pause.
  # rc: 0 ok, 6 other active batch, 3 own phase moved on, other = error.
  "$PYTHON_BIN" "$COMMON" state-guard-recovery --state "$STATE_FILE" \
    --lock "$STATE_LOCK" --nonce "$NONCE" --state-dir "$STATE_DIR" >/dev/null 2>&1
}
watchdog_armed=0
successor_failed=0
INITIAL_TIMER="shangqing-backup-failsafe-$BATCH_ID.timer"
timer_active() { "$SYSTEMCTL_BIN" is-active --quiet "$1" 2>/dev/null; }
stop_successors() {
  # Terminal/budget-exhausted: stop every repeating successor timer.
  local count i
  "$SYSTEMCTL_BIN" stop "$INITIAL_TIMER" >/dev/null 2>&1 || true
  count="$(state_get watchdog_count)"; [[ "$count" =~ ^[0-9]+$ ]] || count=0
  for ((i=1; i<=count+1; i++)); do
    "$SYSTEMCTL_BIN" stop "shangqing-backup-failsafe-$BATCH_ID-watchdog$i.timer" >/dev/null 2>&1 || true
  done
}
mark_arm_failed() {
  "$PYTHON_BIN" "$COMMON" state-update --state "$STATE_FILE" --lock "$STATE_LOCK" \
    --nonce "$NONCE" --from FAILSAFE_TAKEOVER,RECOVERY_FAILED \
    --set "watchdog_arm_failed=true" >/dev/null 2>&1 \
    || alert "watchdog_marker_write_failed manual_review_required"
}
ensure_successor() {
  # Guarantee an independent successor BEFORE guard/recovery: the backup
  # arms a REPEATING timer (OnUnitActiveSec), so this helper being killed
  # at any point still leaves a refiring successor. Fallback (manual/old
  # invocation, initial timer inactive): create a repeating watchdog
  # timer first, then consume budget; a kill between create and count
  # still leaves the repeating timer. Budget is consumed once per helper
  # invocation under a successor lock; exhaustion stops all successors
  # and leaves the manual-review marker (never unbounded, never silent).
  [[ $watchdog_armed -eq 1 ]] && return 0
  exec 7>"$STATE_DIR/$BATCH_ID.successor.lock"
  flock 7
  local count next unit out rc created=""
  count="$(state_get watchdog_count)"; [[ "$count" =~ ^[0-9]+$ ]] || count=0
  if [[ $count -ge $MAX_WATCHDOG ]]; then
    alert "watchdog_budget_exhausted manual_review_required marker_retained"
    mark_arm_failed; stop_successors; successor_failed=1; flock -u 7; return 1
  fi
  next=$((count + 1)); unit="shangqing-backup-failsafe-$BATCH_ID-watchdog$next"
  if ! timer_active "$INITIAL_TIMER" && ! timer_active "$unit.timer" \
     && ! timer_active "shangqing-backup-failsafe-$BATCH_ID-watchdog$count.timer"; then
    local envs=(--setenv="OPS_STATE_DIR=$OPS_STATE_DIR" --setenv="FAILSAFE_STATE_DIR=$STATE_DIR"
      --setenv="MYSQL_ADMIN_USER=$MYSQL_ADMIN_USER" --setenv="PATH=$PATH"
      --setenv="SYSTEMCTL_BIN=$SYSTEMCTL_BIN" --setenv="MYSQL_BIN=$MYSQL_BIN"
      --setenv="CURL_BIN=$CURL_BIN" --setenv="SYSTEMD_RUN_BIN=$SYSTEMD_RUN_BIN"
      --setenv="PYTHON_BIN=$PYTHON_BIN" --setenv="FAILSAFE_SCRIPT=$FAILSAFE_SCRIPT"
      --setenv="SHANGQING_BACKUP_COMMON=$COMMON"
      --setenv="HEALTH_RETRY_SLEEP=${HEALTH_RETRY_SLEEP:-2}"
      --setenv="FAILSAFE_WATCHDOG_SECONDS=$WATCHDOG_SECONDS"
      --setenv="FAILSAFE_MAX_WATCHDOG=$MAX_WATCHDOG")
    [[ "${SHANGQING_TEST_MODE:-}" == "1" ]] && envs+=(--setenv="SHANGQING_TEST_MODE=1")
    if "$SYSTEMD_RUN_BIN" --unit="$unit" --on-active="${WATCHDOG_SECONDS}s" \
        --timer-property=AccuracySec=1s --timer-property=RemainAfterElapse=yes \
        --timer-property="OnUnitActiveSec=${WATCHDOG_SECONDS}s" \
        "${envs[@]}" "$FAILSAFE_SCRIPT" "$BATCH_ID" "$NONCE" >/dev/null 2>&1; then
      created="$unit.timer"
    else
      alert "watchdog_arm_failed count=$next"
      mark_arm_failed; successor_failed=1; flock -u 7; return 1
    fi
  fi
  out="$("$PYTHON_BIN" "$COMMON" state-increment --state "$STATE_FILE" \
    --lock "$STATE_LOCK" --nonce "$NONCE" \
    --from FAILSAFE_TAKEOVER,RECOVERY_FAILED \
    --key watchdog_count --max "$MAX_WATCHDOG" 2>/dev/null)"; rc=$?
  if [[ $rc -ne 0 ]]; then
    # Deterministic count failure: stop successors so a repeating timer
    # cannot refire forever without consuming budget; manual marker.
    alert "watchdog_count_update_failed rc=$rc successors_stopped manual_review_required"
    mark_arm_failed; stop_successors; successor_failed=1; flock -u 7; return 1
  fi
  watchdog_armed=1
  log "successor_ensured count=$next created=${created:-existing_repeating_timer}"
  "$PYTHON_BIN" "$COMMON" state-update --state "$STATE_FILE" --lock "$STATE_LOCK" \
    --nonce "$NONCE" --from FAILSAFE_TAKEOVER,RECOVERY_FAILED \
    --set "watchdog_arm_failed=false" >/dev/null 2>&1 \
    || alert "watchdog_marker_clear_failed successor_armed marker_retained"
  flock -u 7
  return 0
}
defer_to_other_batch() {
  # Another batch owns the pause: never touch service state. The repeating
  # successor (ensured before guard) refires us; deferral is only a
  # success if that successor actually exists.
  alert "deferred_other_active_batch"
  if ensure_successor; then
    exit 0
  fi
  alert "defer_watchdog_arm_failed manual_review_required"
  exit 1
}

if [[ ! -f "$STATE_FILE" ]]; then
  alert "state_file_missing no_recovery_attempted"
  exit 1
fi

# Atomic claim: only from a non-terminal phase. Exit 3 = someone else won.
claim_out="$("$PYTHON_BIN" "$COMMON" state-transition --state "$STATE_FILE" \
  --lock "$STATE_LOCK" --nonce "$NONCE" \
  --from ARMING,ARMED,PAUSED,STAGED,RESTORING --to FAILSAFE_TAKEOVER \
  --set "result=failsafe_takeover" --set "updated_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)" 2>/dev/null)"
claim_rc=$?
if [[ $claim_rc -eq 4 ]]; then
  alert "nonce_mismatch no_recovery_attempted"
  exit 1
fi
phase="$(state_get phase)"
if [[ $claim_rc -eq 3 ]]; then
  case "$phase" in
    COMPLETING|PUBLISHED|FAILED)
      log "batch_already_terminal phase=$phase no_action"
      stop_successors
      exit 0 ;;
    FAILSAFE_TAKEOVER|RECOVERY_FAILED)
      # Watchdog re-entry: re-verify actual service state below; the backup
      # may have stopped the app / enabled read-only after our last recovery.
      log "resuming_idempotent_recovery phase=$phase" ;;
    *)
      alert "unexpected_phase=$phase no_recovery_attempted"
      exit 1 ;;
  esac
elif [[ $claim_rc -ne 0 ]]; then
  alert "claim_failed rc=$claim_rc"
  exit 1
else
  log "takeover_claimed"
fi

# Successor first: guard failure, lock contention, long recovery and
# SIGKILL at any later point all leave the repeating timer as successor.
ensure_successor || alert "successor_ensure_failed recovery_still_attempted marker_retained"
# Per-batch recovery lock: exactly one helper recovers at a time. A second
# helper exits; the repeating successor refires after the holder.
exec 8>"$STATE_DIR/$BATCH_ID.recovery.lock"
if ! flock -n 8; then
  log "another_helper_recovering successor_repeating no_action"
  exit 0
fi
guard_recovery; guard_rc=$?
if [[ $guard_rc -eq 6 ]]; then
  defer_to_other_batch
elif [[ $guard_rc -eq 3 ]]; then
  log "own_phase_moved_on no_action"
  stop_successors
  exit 0
elif [[ $guard_rc -ne 0 ]]; then
  alert "recovery_guard_failed rc=$guard_rc no_service_action successor_repeating"
  exit 1
fi
APP_SERVICE="$(state_get app_service)"; APP_SERVICE="${APP_SERVICE:-saas-server}"
HEALTH_URL="$(state_get health_url)"; HEALTH_URL="${HEALTH_URL:-http://127.0.0.1/health}"
orig_app="$(state_get orig_app_active)"
orig_ro="$(state_get orig_super_read_only)"
intent_stop="$(state_get intent_stop_app)"
intent_ro="$(state_get intent_set_read_only)"

mysql_admin() { "$MYSQL_BIN" -u "$MYSQL_ADMIN_USER" --batch --skip-column-names --binary-mode --local-infile=0 "$@"; }

recovery_ok=1
recheck_guard() {
  guard_recovery; local rc=$?
  if [[ $rc -eq 6 ]]; then defer_to_other_batch; fi
  if [[ $rc -eq 3 ]]; then log "own_phase_moved_on_before_action no_action"; exit 0; fi
  if [[ $rc -ne 0 ]]; then alert "recovery_guard_recheck_failed rc=$rc no_service_action"; exit 1; fi
}
# 1) Undo super_read_only only if this batch set it and it was originally OFF.
if [[ "$intent_ro" == "true" && "$orig_ro" == "off" ]]; then
  recheck_guard
  current_ro="$(mysql_admin -e 'SELECT @@global.super_read_only;' 2>/dev/null | tr -d '[:space:]')"
  if [[ "$current_ro" == "1" ]]; then
    mysql_admin -e 'SET GLOBAL super_read_only=OFF;' >/dev/null 2>&1 || recovery_ok=0
    current_ro="$(mysql_admin -e 'SELECT @@global.super_read_only;' 2>/dev/null | tr -d '[:space:]')"
    [[ "$current_ro" == "0" ]] || recovery_ok=0
  elif [[ "$current_ro" != "0" ]]; then
    recovery_ok=0
  fi
fi
# 2) Start the app only if this batch stopped an originally-active service.
if [[ "$intent_stop" == "true" && "$orig_app" == "active" ]]; then
  recheck_guard
  if ! "$SYSTEMCTL_BIN" is-active --quiet "$APP_SERVICE" 2>/dev/null; then
    "$SYSTEMCTL_BIN" start "$APP_SERVICE" >/dev/null 2>&1 || recovery_ok=0
  fi
  "$SYSTEMCTL_BIN" is-active --quiet "$APP_SERVICE" 2>/dev/null || recovery_ok=0
  # 3) Health verification (bounded).
  if [[ $recovery_ok -eq 1 ]]; then
    healthy=0
    for _ in 1 2 3 4 5 6 7 8 9 10; do
      if "$CURL_BIN" -fsS --max-time 5 "$HEALTH_URL" >/dev/null 2>&1; then healthy=1; break; fi
      sleep "${HEALTH_RETRY_SLEEP:-2}"
    done
    [[ $healthy -eq 1 ]] || recovery_ok=0
  fi
fi

if [[ $recovery_ok -eq 1 ]]; then
  "$PYTHON_BIN" "$COMMON" state-update --state "$STATE_FILE" --lock "$STATE_LOCK" \
    --nonce "$NONCE" --from FAILSAFE_TAKEOVER,RECOVERY_FAILED \
    --set "recovery_done=true" --set "updated_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)" >/dev/null 2>&1 \
    || alert "recovery_done_record_failed"
  backup_alive; alive_rc=$?
  if [[ $alive_rc -ne 1 ]]; then
    # Alive or unknown: never terminalise; repeating successor monitors.
    if [[ $successor_failed -eq 0 ]]; then
      log "takeover_recovery_complete backup_alive_or_unknown=$alive_rc watchdog_monitoring"
      exit 0
    fi
    alert "takeover_recovery_complete backup_alive_or_unknown=$alive_rc watchdog_arm_failed manual_review_required"
    exit 1
  fi
  if [[ $watchdog_armed -eq 0 && "$(state_get watchdog_arm_failed)" == "true" ]]; then
    # Leave the non-terminal marker: it blocks new batches (gate) and is the
    # discoverable record that no watchdog兜底 exists.
    alert "takeover_recovery_complete watchdog_arm_failed marker_retained"
    exit 1
  fi
  "$PYTHON_BIN" "$COMMON" state-transition --state "$STATE_FILE" --lock "$STATE_LOCK" \
    --nonce "$NONCE" --from FAILSAFE_TAKEOVER,RECOVERY_FAILED --to FAILED \
    --set "result=failsafe_takeover" --set "recovery_done=true" \
    --set "updated_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)" >/dev/null 2>&1 || true
  stop_successors
  log "takeover_recovery_complete"
  exit 0
fi

# Recovery failed: keep takeover fact, mark RECOVERY_FAILED, arm bounded retry.
retry="$(state_get retry_count)"; retry="${retry:-0}"
[[ "$retry" =~ ^[0-9]+$ ]] || retry=0
"$PYTHON_BIN" "$COMMON" state-transition --state "$STATE_FILE" --lock "$STATE_LOCK" \
  --nonce "$NONCE" --from FAILSAFE_TAKEOVER,RECOVERY_FAILED --to RECOVERY_FAILED \
  --set "result=recovery_failed" --set "retry_count=$retry" \
  --set "updated_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)" >/dev/null 2>&1 || true
alert "recovery_failed retry=$retry successor_armed=$watchdog_armed"
next=$((retry + 1))
"$PYTHON_BIN" "$COMMON" state-update --state "$STATE_FILE" --lock "$STATE_LOCK" \
  --nonce "$NONCE" --from RECOVERY_FAILED --set "retry_count=$next" >/dev/null 2>&1 \
  || alert "retry_count_record_failed"
# Repeating successor refires for the bounded retry; budget was consumed
# at ensure_successor time. No successor = explicit manual marker.
[[ $successor_failed -eq 1 ]] && alert "retry_no_successor marker_retained manual_review_required"
exit 1
