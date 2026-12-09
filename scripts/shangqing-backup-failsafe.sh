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
    COMPLETING|PUBLISHED)
      log "normal_completion_already_claimed phase=$phase no_action"
      exit 0 ;;
    FAILSAFE_TAKEOVER|RECOVERY_FAILED)
      if [[ "$(state_get recovery_done)" == "true" ]]; then
        log "takeover_recovery_already_done phase=$phase"
        exit 0
      fi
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

APP_SERVICE="$(state_get app_service)"; APP_SERVICE="${APP_SERVICE:-saas-server}"
HEALTH_URL="$(state_get health_url)"; HEALTH_URL="${HEALTH_URL:-http://127.0.0.1/health}"
orig_app="$(state_get orig_app_active)"
orig_ro="$(state_get orig_super_read_only)"
intent_stop="$(state_get intent_stop_app)"
intent_ro="$(state_get intent_set_read_only)"

mysql_admin() { "$MYSQL_BIN" -u "$MYSQL_ADMIN_USER" --batch --skip-column-names "$@"; }

recovery_ok=1
# 1) Undo super_read_only only if this batch set it and it was originally OFF.
if [[ "$intent_ro" == "true" && "$orig_ro" == "off" ]]; then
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
    --set "recovery_done=true" --set "updated_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)" >/dev/null 2>&1 || true
  # If we were in RECOVERY_FAILED, keep the takeover fact; phase stays failed
  # only when recovery previously failed -- record completion via recovery_done.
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
alert "recovery_failed retry=$retry"
if [[ $retry -lt $MAX_RETRIES ]]; then
  next=$((retry + 1))
  "$PYTHON_BIN" "$COMMON" state-update --state "$STATE_FILE" --lock "$STATE_LOCK" \
    --nonce "$NONCE" --from RECOVERY_FAILED --set "retry_count=$next" >/dev/null 2>&1 || true
  delay=$((next * 60))
  "$SYSTEMD_RUN_BIN" --unit="shangqing-backup-failsafe-${BATCH_ID}-retry${next}" \
    --on-active="${delay}s" --timer-property=AccuracySec=1s \
    --timer-property=RemainAfterElapse=yes \
    --setenv="OPS_STATE_DIR=$OPS_STATE_DIR" \
    --setenv="FAILSAFE_STATE_DIR=$STATE_DIR" \
    "$FAILSAFE_SCRIPT" "$BATCH_ID" "$NONCE" >/dev/null 2>&1 \
    || alert "retry_timer_arm_failed"
fi
exit 1
