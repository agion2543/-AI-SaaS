#!/usr/bin/env bash
# Failsafe helper: invoked by the transient timer armed by shangqing-backup.sh.
# Claims the batch in the state lock (FAILSAFE_TAKEOVER) before recovering, so a
# taken-over batch can never be published. Recovery is idempotent and only
# undoes what this batch intended (intent flags + original state). It never
# takes the global backup/restore lock and never prints credentials.
#
# Fifth round (F-P1-1..3): claim-front deterministic failures consume a
# bounded preclaim budget keyed by (timer chain, nonce) and stop only their
# own chain at the bound; terminal transitions fail closed (no successor
# cleanup, nonzero exit, manual-review marker); the transient service runs
# under RuntimeMaxSec (set at arm time) and children never inherit lock fds.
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
PRECLAIM_MAX="${FAILSAFE_PRECLAIM_MAX:-5}"
RUNTIME_MAX="${FAILSAFE_RUNTIME_MAX_SECONDS:-300}"
OWN_TIMER="${FAILSAFE_OWN_TIMER:-}"
INITIAL_TIMER="shangqing-backup-failsafe-$BATCH_ID.timer"
ALERT_LOG="$OPS_STATE_DIR/backup-failsafe-alert.log"
ALERT_LOG_MAX="${FAILSAFE_ALERT_LOG_MAX_BYTES:-1048576}"
SUMMARY_FILE="$OPS_STATE_DIR/backup-failsafe-status"
MANUAL_MARKER="$STATE_DIR/$BATCH_ID.manual-review"
LOCK_WAIT="${FAILSAFE_LOCK_WAIT_SECONDS:-15}"
PRECLAIM_LOCK_WAIT="${FAILSAFE_PRECLAIM_LOCK_WAIT_SECONDS:-5}"
successors_stopped=0

# Unified decimal parsing (H-P1-1): length-capped, leading zeros stripped,
# never octal. Invalid input -> default + nonzero; callers fail closed.
NORM_UINT=0
norm_uint() { # value default min max
  local v="$1" def="$2" min="$3" max="$4"
  if [[ ! "$v" =~ ^[0-9]+$ || ${#v} -gt 9 ]]; then NORM_UINT="$def"; return 1; fi
  while [[ ${#v} -gt 1 && "$v" == 0* ]]; do v="${v#0}"; done
  v=$((10#$v))
  (( v < min )) && v=$min
  (( v > max )) && v=$max
  NORM_UINT="$v"; return 0
}
log() { printf '%s shangqing-backup-failsafe batch=%s %s\n' "$(date -Is)" "$BATCH_ID" "$*"; }
alert() {
  log "ALERT $*"
  install -d -m 700 "$OPS_STATE_DIR" 6>&- 7>&- 8>&- 2>/dev/null || true
  # Bounded alert log: one rotated generation, total <= ~2x cap + one line.
  (
    flock -w 2 9 2>/dev/null || true
    if [[ -f "$ALERT_LOG" ]]; then
      size="$(stat -c %s "$ALERT_LOG" 2>/dev/null || echo 0)"
      norm_uint "$size" 0 0 999999999 || true; size="$NORM_UINT"
      norm_uint "$ALERT_LOG_MAX" 1048576 1024 67108864 || true
      if (( size > NORM_UINT )); then
        mv -f "$ALERT_LOG" "$ALERT_LOG.1" 2>/dev/null || true
      fi
    fi
    printf '%s batch=%s %s\n' "$(date -Is)" "$BATCH_ID" "$*" >> "$ALERT_LOG" 2>/dev/null || true
    chmod 600 "$ALERT_LOG" 2>/dev/null || true
  ) 9>"$OPS_STATE_DIR/.backup-failsafe-alert.lock" 6>&- 7>&- 8>&- 2>/dev/null || true
}
# Children must never inherit lock fds 6/7/8: a surviving child would keep
# the successor/recovery lock after this helper is killed.
sysctl() { "$SYSTEMCTL_BIN" "$@" 6>&- 7>&- 8>&-; }
pycommon() { "$PYTHON_BIN" "$COMMON" "$@" 6>&- 7>&- 8>&-; }

valid_own_timer() {
  [[ "$OWN_TIMER" == "$INITIAL_TIMER" ]] && return 0
  [[ "$OWN_TIMER" =~ ^shangqing-backup-failsafe-"$BATCH_ID"-watchdog[0-9]+\.timer$ ]]
}
chain_kind() {
  if [[ "$OWN_TIMER" == "$INITIAL_TIMER" ]]; then echo initial
  elif [[ "$OWN_TIMER" =~ -watchdog([0-9]+)\.timer$ ]]; then echo "watchdog${BASH_REMATCH[1]}"
  else echo manual; fi
}
nonce_hash() { printf %s "$NONCE" | sha256sum 6>&- 7>&- 8>&- | cut -c1-12; }
preclaim_file() { echo "$STATE_DIR/$BATCH_ID.preclaim-$(chain_kind)-$(nonce_hash).count"; }

write_summary() { # status reason phase -- Go-readable, no nonce, atomic
  local tmp="$SUMMARY_FILE.tmp.$$"
  if [[ -e "$SUMMARY_FILE" && ! -f "$SUMMARY_FILE" ]]; then return 1; fi
  install -d -m 700 "$OPS_STATE_DIR" 6>&- 7>&- 8>&- 2>/dev/null || return 1
  printf 'status=%s\nreason=%s\nphase=%s\nbatch_id=%s\nupdated_at=%s\n' \
    "$1" "$2" "$3" "$BATCH_ID" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "$tmp" 2>/dev/null || return 1
  chmod 600 "$tmp" 2>/dev/null || true
  mv -f "$tmp" "$SUMMARY_FILE" 2>/dev/null || { rm -f "$tmp" 2>/dev/null; return 1; }
}
write_manual_marker() { # reason phase rc
  install -d -m 700 "$STATE_DIR" 6>&- 7>&- 8>&- 2>/dev/null || true
  if [[ -e "$MANUAL_MARKER" && ! -f "$MANUAL_MARKER" ]]; then
    alert "manual_marker_write_failed reason=$1 marker_not_regular_file"
    write_summary manual_review "$1" "$2" || alert "failsafe_summary_write_failed reason=$1"
    return 1
  fi
  printf 'batch_id=%s\nreason=%s\nphase=%s\nrc=%s\nown_timer=%s\nupdated_at=%s\n' \
    "$BATCH_ID" "$1" "$2" "$3" "${OWN_TIMER:-unknown}" \
    "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "$MANUAL_MARKER.tmp.$$" 2>/dev/null \
    && mv -f "$MANUAL_MARKER.tmp.$$" "$MANUAL_MARKER" 2>/dev/null \
    || alert "manual_marker_write_failed reason=$1"
  chmod 600 "$MANUAL_MARKER" 2>/dev/null || true
  write_summary manual_review "$1" "$2" \
    || alert "failsafe_summary_write_failed reason=$1"
}
clear_manual_marker() {
  # Only clear our own batch's marker/summary; never erase another batch's.
  rm -f "$MANUAL_MARKER" 2>/dev/null || true
  if [[ -f "$SUMMARY_FILE" ]] && grep -qx "batch_id=$BATCH_ID" "$SUMMARY_FILE" 2>/dev/null; then
    write_summary ok recovered FAILED || true
  fi
}
stop_timer_verified() { # unit -> 0 only if confirmed inactive/not-found
  sysctl stop "$1" >/dev/null 2>&1 || true
  ! sysctl is-active --quiet "$1" 2>/dev/null
}
stop_own_chain() {
  if valid_own_timer; then stop_timer_verified "$OWN_TIMER"; return $?; fi
  return 1
}
stop_all_batch_timers() {
  # Only for state-class failures where no chain of THIS batch can claim.
  # Count unreadable (python/state/flock may be the failure): enumerate this
  # batch's deterministic watchdog names up to the watchdog cap instead of
  # leaving unknown repeating timers running.
  local rc=0 unit count i limit
  stop_timer_verified "$INITIAL_TIMER" || rc=1
  count="$(state_get watchdog_count 2>/dev/null)"
  if norm_uint "$count" 0 0 180; then limit=$((NORM_UINT + 1));
  else norm_uint "$MAX_WATCHDOG" 180 0 180 || true; limit="$NORM_UINT"; rc=1; fi
  (( limit > 181 )) && { limit=181; rc=1; }
  for ((i=1; i<=limit; i++)); do
    unit="shangqing-backup-failsafe-$BATCH_ID-watchdog$i.timer"
    stop_timer_verified "$unit" || rc=1
  done
  return $rc
}

# Bounded claim-front failure path. Pure bash (python/state may be the
# failure). Counter keyed by (chain, nonce): a wrong-nonce chain burns only
# its own budget and stops only its own timer. scope: own | all.
preclaim_fail() { # reason exit_code scope
  local reason="$1" rc="$2" scope="${3:-own}" file count=0 line
  file="$(preclaim_file)"
  install -d -m 700 "$STATE_DIR" 2>/dev/null || true
  if ! exec 6>"$STATE_DIR/$BATCH_ID.preclaim.lock"; then
    alert "preclaim_counter_lock_open_failed reason=$reason manual_review_required"
    write_manual_marker "$reason" unknown "$rc"
    if [[ "$scope" == "all" ]]; then stop_all_batch_timers || true; else stop_own_chain || true; fi
    exit "$rc"
  fi
  if ! flock -w "$PRECLAIM_LOCK_WAIT" 6; then
    # Counter itself unavailable (flock missing / lock held / timeout):
    # bounded at this invocation by stopping the chain, never refire
    # forever without consuming budget. Marker+summary make it manual.
    exec 6>&-
    alert "preclaim_counter_lock_unavailable reason=$reason chain_stopped manual_review_required"
    write_manual_marker "$reason" unknown "$rc"
    if [[ "$scope" == "all" ]]; then stop_all_batch_timers || alert "preclaim_stop_timers_unverified reason=$reason"; else stop_own_chain || alert "preclaim_stop_own_timer_unverified reason=$reason"; fi
    exit "$rc"
  fi
  if [[ -e "$file" && ! -f "$file" ]]; then
    flock -u 6; exec 6>&-
    alert "preclaim_counter_not_regular_file reason=$reason chain_stopped manual_review_required"
    write_manual_marker "$reason" unknown "$rc"
    if [[ "$scope" == "all" ]]; then stop_all_batch_timers || true; else stop_own_chain || true; fi
    exit "$rc"
  fi
  if [[ -f "$file" ]]; then
    count=""
    while IFS= read -r line; do
      case "$line" in count=*) count="${line#count=}";; esac
    done < "$file"
    if ! norm_uint "$count" 0 0 999999; then
      flock -u 6; exec 6>&-
      alert "preclaim_counter_value_invalid reason=$reason chain_stopped manual_review_required"
      write_manual_marker "$reason" unknown "$rc"
      if [[ "$scope" == "all" ]]; then stop_all_batch_timers || true; else stop_own_chain || true; fi
      exit "$rc"
    fi
    count="$NORM_UINT"
  fi
  count=$((count + 1))
  if ! printf 'count=%s\nreason=%s\nlast_at=%s\n' "$count" "$reason" \
       "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "$file.tmp.$$" 2>/dev/null \
     || ! mv -f "$file.tmp.$$" "$file" 2>/dev/null; then
    flock -u 6; exec 6>&-
    alert "preclaim_counter_write_failed reason=$reason manual_review_required"
    write_manual_marker "$reason" unknown "$rc"
    if [[ "$scope" == "all" ]]; then stop_all_batch_timers || true; else stop_own_chain || true; fi
    exit "$rc"
  fi
  chmod 600 "$file" 2>/dev/null || true
  flock -u 6; exec 6>&-
  if (( count == 1 )); then
    alert "preclaim_failure reason=$reason count=$count max=$PRECLAIM_MAX"
  else
    log "preclaim_failure reason=$reason count=$count max=$PRECLAIM_MAX"
  fi
  if (( count >= PRECLAIM_MAX )); then
    alert "preclaim_budget_exhausted reason=$reason count=$count manual_review_required"
    write_manual_marker "$reason" unknown "$rc"
    if [[ "$scope" == "all" ]]; then
      stop_all_batch_timers || alert "preclaim_stop_timers_unverified reason=$reason"
    else
      stop_own_chain || alert "preclaim_stop_own_timer_unverified reason=$reason"
    fi
  fi
  exit "$rc"
}

# ---- config / argument validation (all bounded via preclaim_fail) ----
config_invalid=0
norm_uint "$WATCHDOG_SECONDS" 60 1 3600 || config_invalid=1; WATCHDOG_SECONDS="$NORM_UINT"
norm_uint "$MAX_WATCHDOG" 180 0 180 || config_invalid=1; MAX_WATCHDOG="$NORM_UINT"
norm_uint "$PRECLAIM_MAX" 5 1 20 || config_invalid=1; PRECLAIM_MAX="$NORM_UINT"
norm_uint "$RUNTIME_MAX" 300 60 900 || config_invalid=1; RUNTIME_MAX="$NORM_UINT"
norm_uint "$LOCK_WAIT" 15 0 60 || config_invalid=1; LOCK_WAIT="$NORM_UINT"
norm_uint "$PRECLAIM_LOCK_WAIT" 5 0 30 || config_invalid=1; PRECLAIM_LOCK_WAIT="$NORM_UINT"
norm_uint "$ALERT_LOG_MAX" 1048576 1024 67108864 || config_invalid=1; ALERT_LOG_MAX="$NORM_UINT"
if [[ $config_invalid -eq 1 ]]; then
  PRECLAIM_MAX=5; PRECLAIM_LOCK_WAIT=5
  preclaim_fail config_invalid 2 own
fi
if [[ ! "$BATCH_ID" =~ ^[A-Za-z0-9][A-Za-z0-9-]{7,63}$ || ! "$NONCE" =~ ^[0-9a-f]{32}$ ]]; then
  echo "usage: shangqing-backup-failsafe.sh <batch_id> <nonce>" >&2
  # Deterministic, no recovery possible: stop own chain immediately if known.
  if [[ "$OWN_TIMER" =~ ^shangqing-backup-failsafe-[A-Za-z0-9-]+\.timer$ ]]; then
    alert "bad_args stopping_own_timer"
    stop_timer_verified "$OWN_TIMER" || alert "bad_args_stop_own_timer_unverified"
  fi
  exit 2
fi
if [[ "${SHANGQING_TEST_MODE:-}" != "1" && "$(id -u)" -ne 0 ]]; then
  preclaim_fail not_root 2 own
fi
command -v "$PYTHON_BIN" >/dev/null || preclaim_fail python_missing 2 own
command -v flock >/dev/null || preclaim_fail flock_missing 2 own

state_get() { # key -> value (locked read via common)
  pycommon state-read --state "$STATE_FILE" --lock "$STATE_LOCK" 2>/dev/null \
    | sed -n "s/^$1=//p" 6>&- 7>&- 8>&- | head -n 1 6>&- 7>&- 8>&-
}

backup_alive() {
  # Tri-state: 0 = confirmed alive (pid + starttime match),
  # 1 = confirmed dead (no such pid, or pid reused with other starttime),
  # 2 = unknown (pid/starttime unreadable) -> callers fail closed and
  # never terminalise on unknown.
  local pid start current
  pid="$(state_get backup_pid)"; start="$(state_get backup_starttime)"
  [[ "$pid" =~ ^[0-9]+$ && ${#pid} -le 9 ]] || return 2
  norm_uint "$pid" 0 0 999999999 || return 2; pid="$NORM_UINT"
  [[ -d "/proc/$pid" ]] || return 1
  [[ "$start" =~ ^[0-9]+$ && ${#start} -le 18 ]] || return 2
  current="$(awk '{print $22}' "/proc/$pid/stat" 6>&- 7>&- 8>&- 2>/dev/null)"
  [[ "$current" =~ ^[0-9]+$ && ${#current} -le 18 ]] || return 2
  [[ "$current" == "$start" ]] && return 0
  return 1
}
guard_recovery() {
  # Locked recheck: own phase still takeover AND no other active pause.
  # rc: 0 ok, 6 other active batch, 3 own phase moved on, other = error.
  pycommon state-guard-recovery --state "$STATE_FILE" \
    --lock "$STATE_LOCK" --nonce "$NONCE" --state-dir "$STATE_DIR" >/dev/null 2>&1
}
watchdog_armed=0
successor_failed=0
timer_active() { sysctl is-active --quiet "$1" 2>/dev/null; }
stop_successors() {
  # Stop every repeating successor timer AND verify; nonzero if any may
  # still be active or enumeration is incomplete. Callers must propagate.
  local count i rc=0 limit
  stop_timer_verified "$INITIAL_TIMER" || rc=1
  count="$(state_get watchdog_count)"
  if norm_uint "$count" 0 0 180; then limit=$((NORM_UINT + 1));
  else
    alert "stop_successors_count_unreadable enumeration_by_cap"
    norm_uint "$MAX_WATCHDOG" 180 0 180 || true; limit="$NORM_UINT"; rc=1
  fi
  (( limit > 181 )) && { limit=181; rc=1; }
  for ((i=1; i<=limit; i++)); do
    stop_timer_verified "shangqing-backup-failsafe-$BATCH_ID-watchdog$i.timer" || rc=1
  done
  return $rc
}
mark_arm_failed() {
  pycommon state-update --state "$STATE_FILE" --lock "$STATE_LOCK" \
    --nonce "$NONCE" --from FAILSAFE_TAKEOVER,RECOVERY_FAILED \
    --set "watchdog_arm_failed=true" >/dev/null 2>&1 \
    || { alert "watchdog_marker_write_failed manual_review_required"
         write_manual_marker watchdog_arm_failed FAILSAFE_TAKEOVER 1; }
}
arm_envs() { # unit -> env args for systemd-run (own timer identity included)
  local unit="$1"
  ARM_ENVS=(--setenv="OPS_STATE_DIR=$OPS_STATE_DIR" --setenv="FAILSAFE_STATE_DIR=$STATE_DIR"
    --setenv="MYSQL_ADMIN_USER=$MYSQL_ADMIN_USER" --setenv="PATH=$PATH"
    --setenv="SYSTEMCTL_BIN=$SYSTEMCTL_BIN" --setenv="MYSQL_BIN=$MYSQL_BIN"
    --setenv="CURL_BIN=$CURL_BIN" --setenv="SYSTEMD_RUN_BIN=$SYSTEMD_RUN_BIN"
    --setenv="PYTHON_BIN=$PYTHON_BIN" --setenv="FAILSAFE_SCRIPT=$FAILSAFE_SCRIPT"
    --setenv="SHANGQING_BACKUP_COMMON=$COMMON"
    --setenv="HEALTH_RETRY_SLEEP=${HEALTH_RETRY_SLEEP:-2}"
    --setenv="FAILSAFE_WATCHDOG_SECONDS=$WATCHDOG_SECONDS"
    --setenv="FAILSAFE_MAX_WATCHDOG=$MAX_WATCHDOG"
    --setenv="FAILSAFE_PRECLAIM_MAX=$PRECLAIM_MAX" --setenv="FAILSAFE_PRECLAIM_LOCK_WAIT_SECONDS=$PRECLAIM_LOCK_WAIT"
    --setenv="FAILSAFE_RUNTIME_MAX_SECONDS=$RUNTIME_MAX"
    --setenv="FAILSAFE_OWN_TIMER=$unit.timer")
  [[ "${SHANGQING_TEST_MODE:-}" == "1" ]] && ARM_ENVS+=(--setenv="SHANGQING_TEST_MODE=1")
}
# Exec wrapper: if the helper script is missing/unreadable the wrapper (in
# the unit definition itself) still runs, consumes the same preclaim budget
# and stops its own timer at the bound. Last two args stay batch/nonce.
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
active_successor_timer() { # sets ACTIVE_SUCCESSOR, rc0 if a timer is active
  local count i limit
  ACTIVE_SUCCESSOR=""
  if timer_active "$INITIAL_TIMER"; then ACTIVE_SUCCESSOR="$INITIAL_TIMER"; return 0; fi
  count="$(state_get watchdog_count)"
  if norm_uint "$count" 0 0 180; then limit=$((NORM_UINT + 1)); else limit=181; fi
  (( limit > 181 )) && limit=181
  for ((i=1; i<=limit; i++)); do
    if timer_active "shangqing-backup-failsafe-$BATCH_ID-watchdog$i.timer"; then
      ACTIVE_SUCCESSOR="shangqing-backup-failsafe-$BATCH_ID-watchdog$i.timer"; return 0
    fi
  done
  return 1
}
create_successor_timer() { # unit(no .timer) -> systemd-run repeating watchdog
  local unit="$1"
  [[ -r "$FAILSAFE_SCRIPT" ]] || return 1
  arm_envs "$unit"
  "$SYSTEMD_RUN_BIN" --unit="$unit" --on-active="${WATCHDOG_SECONDS}s" \
    --timer-property=AccuracySec=1s --timer-property=RemainAfterElapse=yes \
    --timer-property="OnUnitActiveSec=${WATCHDOG_SECONDS}s" \
    --property="RuntimeMaxSec=${RUNTIME_MAX}s" --property=TimeoutStopSec=30s \
    --property=KillMode=control-group --property=User=root \
    "${ARM_ENVS[@]}" /bin/bash -c "$EXEC_WRAPPER" sh \
    "$FAILSAFE_SCRIPT" "$BATCH_ID" "$NONCE" 6>&- 7>&- 8>&- >/dev/null 2>&1
}
# Bounded ensure-failure budget, owner-only (recovery lock serialises it):
# local counter because state writes may be the failing cause. Exhaustion
# stops successors + manual marker; never unbounded refire.
record_ensure_failure() { # reason
  local reason="$1" fail_file="$STATE_DIR/$BATCH_ID.watchdog-count-fail.count"
  local fail_count=0 line2
  successor_failed=1
  if [[ -e "$fail_file" && ! -f "$fail_file" ]]; then
    fail_count="$PRECLAIM_MAX"
  else
    if [[ -f "$fail_file" ]]; then
      fail_count=""
      while IFS= read -r line2; do case "$line2" in count=*) fail_count="${line2#count=}";; esac; done < "$fail_file"
      if norm_uint "$fail_count" 0 0 999999; then fail_count="$NORM_UINT"; else fail_count="$PRECLAIM_MAX"; fi
    fi
    fail_count=$((fail_count + 1))
    if ! printf 'count=%s\nreason=%s\n' "$fail_count" "$reason" > "$fail_file.tmp.$$" 2>/dev/null \
       || ! mv -f "$fail_file.tmp.$$" "$fail_file" 2>/dev/null; then
      fail_count="$PRECLAIM_MAX"
    fi
  fi
  mark_arm_failed; write_manual_marker "$reason" FAILSAFE_TAKEOVER 1
  if (( fail_count >= PRECLAIM_MAX )); then
    if stop_successors; then successors_stopped=1; fi
    alert "ensure_failure reason=$reason local_fail_count=$fail_count successors_stopped=$successors_stopped manual_review_required"
  elif active_successor_timer; then
    alert "ensure_failure reason=$reason local_fail_count=$fail_count successors_stopped=0 successor_timer_active=$ACTIVE_SUCCESSOR manual_review_required"
  else
    alert "ensure_failure reason=$reason local_fail_count=$fail_count successors_stopped=0 successor_timer_active=none manual_review_required"
  fi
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
  if ! exec 7>"$STATE_DIR/$BATCH_ID.successor.lock"; then
    record_ensure_failure successor_lock_open_failed; return 1
  fi
  if ! flock -w "$LOCK_WAIT" 7; then
    exec 7>&-; record_ensure_failure successor_lock_timeout; return 1
  fi
  local count next unit out rc created=""
  count="$(state_get watchdog_count)"
  if ! norm_uint "$count" 0 0 180; then
    flock -u 7; exec 7>&-; record_ensure_failure watchdog_count_invalid; return 1
  fi
  count="$NORM_UINT"
  if [[ $count -ge $MAX_WATCHDOG ]]; then
    mark_arm_failed; write_manual_marker watchdog_budget_exhausted FAILSAFE_TAKEOVER 1
    if stop_successors; then successors_stopped=1; else alert "budget_exhausted_stop_successors_unverified"; fi
    successor_failed=1
    alert "watchdog_budget_exhausted successors_stopped=$successors_stopped manual_review_required"
    flock -u 7; exec 7>&-; return 1
  fi
  next=$((count + 1)); unit="shangqing-backup-failsafe-$BATCH_ID-watchdog$next"
  if ! timer_active "$INITIAL_TIMER" && ! timer_active "$unit.timer" \
     && ! timer_active "shangqing-backup-failsafe-$BATCH_ID-watchdog$count.timer"; then
    if create_successor_timer "$unit"; then
      created="$unit.timer"
    else
      flock -u 7; exec 7>&-; record_ensure_failure watchdog_arm_failed; return 1
    fi
  fi
  out="$(pycommon state-increment --state "$STATE_FILE" \
    --lock "$STATE_LOCK" --nonce "$NONCE" \
    --from FAILSAFE_TAKEOVER,RECOVERY_FAILED \
    --key watchdog_count --max "$MAX_WATCHDOG" 2>/dev/null)"; rc=$?
  if [[ $rc -ne 0 ]]; then
    # G-P1-2/H-P1-2: owner-only bounded local budget; never stop first.
    flock -u 7; exec 7>&-
    record_ensure_failure watchdog_count_update_failed
    return 1
  fi
  rm -f "$STATE_DIR/$BATCH_ID.watchdog-count-fail.count" 2>/dev/null || true
  watchdog_armed=1
  log "successor_ensured count=$next created=${created:-existing_repeating_timer}"
  pycommon state-update --state "$STATE_FILE" --lock "$STATE_LOCK" \
    --nonce "$NONCE" --from FAILSAFE_TAKEOVER,RECOVERY_FAILED \
    --set "watchdog_arm_failed=false" >/dev/null 2>&1 \
    || alert "watchdog_marker_clear_failed successor_armed manual_marker_attempted"
  flock -u 7; exec 7>&-
  return 0
}
defer_to_other_batch() {
  # Another batch owns the pause: never touch service state. Successor was
  # ensured once by the recovery owner before guard; never re-ensure here
  # (double budget consumption). Deferral succeeds only with a verified
  # active successor timer and no ensure failure this invocation.
  alert "deferred_other_active_batch successor_failed=$successor_failed watchdog_armed=$watchdog_armed"
  if [[ $successor_failed -eq 0 ]] && active_successor_timer; then
    log "deferred successor_timer_active=$ACTIVE_SUCCESSOR"
    exit 0
  fi
  alert "defer_no_verified_successor manual_review_required"
  write_manual_marker defer_no_verified_successor FAILSAFE_TAKEOVER 1
  exit 1
}
terminal_already() { # phase: stop successors verified or fail closed
  log "batch_already_terminal phase=$1 no_action"
  if stop_successors; then
    clear_manual_marker
    exit 0
  fi
  alert "terminal_stop_successors_unverified phase=$1 manual_review_required"
  write_manual_marker terminal_stop_successors_unverified "$1" 1
  exit 1
}

if [[ ! -f "$STATE_FILE" ]]; then
  if valid_own_timer; then preclaim_fail state_missing 1 own
  else preclaim_fail state_missing 1 all; fi
fi

# Atomic claim: only from a non-terminal phase. Exit 3 = someone else won.
claim_out="$(pycommon state-transition --state "$STATE_FILE" \
  --lock "$STATE_LOCK" --nonce "$NONCE" \
  --from ARMING,ARMED,PAUSED,STAGED,RESTORING --to FAILSAFE_TAKEOVER \
  --set "result=failsafe_takeover" --set "updated_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)" 2>/dev/null)"
claim_rc=$?
if [[ $claim_rc -eq 4 ]]; then
  preclaim_fail nonce_mismatch 1 own
fi
phase="$(state_get phase)"
if [[ $claim_rc -eq 3 ]]; then
  case "$phase" in
    COMPLETING|PUBLISHED|FAILED)
      terminal_already "$phase" ;;
    FAILSAFE_TAKEOVER|RECOVERY_FAILED)
      # Watchdog re-entry: re-verify actual service state below; the backup
      # may have stopped the app / enabled read-only after our last recovery.
      log "resuming_idempotent_recovery phase=$phase" ;;
    *)
      if valid_own_timer; then preclaim_fail unexpected_phase 1 own
      else preclaim_fail unexpected_phase 1 all; fi ;;
  esac
elif [[ $claim_rc -ne 0 ]]; then
  if valid_own_timer; then preclaim_fail "claim_failed_rc$claim_rc" 1 own
  else preclaim_fail "claim_failed_rc$claim_rc" 1 all; fi
else
  log "takeover_claimed"
fi
# Claim/resume succeeded: clear only our own chain's preclaim budget.
rm -f "$(preclaim_file)" 2>/dev/null || true
write_summary takeover failsafe_takeover FAILSAFE_TAKEOVER || true

# Recovery ownership first (H-P1-2): exactly one helper may ensure/consume
# successor budget, stop timers, or recover. A non-owner never consumes
# shared/local failure budget and never stops the holder's successors; it
# only verifies a successor timer is active, or creates one (no budget
# consumption, no stopping) if none is visible.
if ! exec 8>"$STATE_DIR/$BATCH_ID.recovery.lock"; then
  alert "recovery_lock_open_failed manual_review_required no_service_action"
  write_manual_marker recovery_lock_open_failed FAILSAFE_TAKEOVER 1
  exit 1
fi
if ! flock -n 8; then
  # Holder may be inside ensure_successor right now: briefly poll for its
  # timer before concluding none exists (avoids duplicate watchdog units).
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do
    if active_successor_timer; then
      log "another_helper_recovering successor_timer_active=$ACTIVE_SUCCESSOR no_budget_consumed no_action"
      exit 0
    fi
    sleep 0.1 6>&- 7>&- 8>&-
  done
  count="$(state_get watchdog_count)"
  if norm_uint "$count" 0 0 180 && [[ $NORM_UINT -eq 0 && $MAX_WATCHDOG -gt 0 ]]; then
    unit="shangqing-backup-failsafe-$BATCH_ID-watchdog1"
    if timer_active "$unit.timer" || create_successor_timer "$unit" || timer_active "$unit.timer"; then
      log "another_helper_recovering successor_created=$unit.timer no_budget_consumed no_action"
      exit 0
    fi
  fi
  alert "another_helper_recovering successor_timer_active=none ensure_failed_nonowner manual_review_required"
  write_manual_marker successor_ensure_failed_nonowner FAILSAFE_TAKEOVER 1
  exit 1
fi
# Owner: successor before guard/recovery so guard failure, long recovery
# and SIGKILL leave the repeating timer as successor.
ensure_successor || alert "successor_ensure_failed recovery_still_attempted successor_failed=$successor_failed successors_stopped=$successors_stopped"
guard_recovery; guard_rc=$?
if [[ $guard_rc -eq 6 ]]; then
  defer_to_other_batch
elif [[ $guard_rc -eq 3 ]]; then
  phase="$(state_get phase)"
  case "$phase" in
    COMPLETING|PUBLISHED|FAILED) terminal_already "$phase" ;;
    *) alert "guard_phase_moved_on_unexpected phase=$phase manual_review_required"
       write_manual_marker guard_phase_unexpected "${phase:-unknown}" 1
       exit 1 ;;
  esac
elif [[ $guard_rc -ne 0 ]]; then
  if active_successor_timer; then
    alert "recovery_guard_failed rc=$guard_rc no_service_action successor_timer_active=$ACTIVE_SUCCESSOR"
  else
    alert "recovery_guard_failed rc=$guard_rc no_service_action successor_timer_active=none manual_review_required"
    write_manual_marker recovery_guard_failed FAILSAFE_TAKEOVER 1
  fi
  exit 1
fi
APP_SERVICE="$(state_get app_service)"; APP_SERVICE="${APP_SERVICE:-saas-server}"
HEALTH_URL="$(state_get health_url)"; HEALTH_URL="${HEALTH_URL:-http://127.0.0.1/health}"
orig_app="$(state_get orig_app_active)"
orig_ro="$(state_get orig_super_read_only)"
intent_stop="$(state_get intent_stop_app)"
intent_ro="$(state_get intent_set_read_only)"

mysql_admin() { "$MYSQL_BIN" -u "$MYSQL_ADMIN_USER" --batch --skip-column-names --binary-mode --local-infile=0 "$@" 6>&- 7>&- 8>&-; }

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
  current_ro="$(mysql_admin -e 'SELECT @@global.super_read_only;' 2>/dev/null | tr -d '[:space:]' 6>&- 7>&- 8>&-)"
  if [[ "$current_ro" == "1" ]]; then
    mysql_admin -e 'SET GLOBAL super_read_only=OFF;' >/dev/null 2>&1 || recovery_ok=0
    current_ro="$(mysql_admin -e 'SELECT @@global.super_read_only;' 2>/dev/null | tr -d '[:space:]' 6>&- 7>&- 8>&-)"
    [[ "$current_ro" == "0" ]] || recovery_ok=0
  elif [[ "$current_ro" != "0" ]]; then
    recovery_ok=0
  fi
fi
# 2) Start the app only if this batch stopped an originally-active service.
if [[ "$intent_stop" == "true" && "$orig_app" == "active" ]]; then
  recheck_guard
  if ! sysctl is-active --quiet "$APP_SERVICE" 2>/dev/null; then
    sysctl start "$APP_SERVICE" >/dev/null 2>&1 || recovery_ok=0
  fi
  sysctl is-active --quiet "$APP_SERVICE" 2>/dev/null || recovery_ok=0
  # 3) Health verification (bounded).
  if [[ $recovery_ok -eq 1 ]]; then
    healthy=0
    for _ in 1 2 3 4 5 6 7 8 9 10; do
      if "$CURL_BIN" -fsS --max-time 5 "$HEALTH_URL" 6>&- 7>&- 8>&- >/dev/null 2>&1; then healthy=1; break; fi
      sleep "${HEALTH_RETRY_SLEEP:-2}" 6>&- 7>&- 8>&-
    done
    [[ $healthy -eq 1 ]] || recovery_ok=0
  fi
fi

if [[ $recovery_ok -eq 1 ]]; then
  record_failed=0
  pycommon state-update --state "$STATE_FILE" --lock "$STATE_LOCK" \
    --nonce "$NONCE" --from FAILSAFE_TAKEOVER,RECOVERY_FAILED \
    --set "recovery_done=true" --set "updated_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)" >/dev/null 2>&1 \
    || record_failed=1
  backup_alive; alive_rc=$?
  if [[ $alive_rc -ne 1 ]]; then
    # Alive or unknown: never terminalise; repeating successor monitors.
    if [[ $record_failed -eq 1 ]]; then
      alert "recovery_done_record_failed manual_review_required"
      write_manual_marker recovery_done_record_failed FAILSAFE_TAKEOVER 1
      exit 1
    fi
    if [[ $successor_failed -eq 0 ]]; then
      log "takeover_recovery_complete backup_alive_or_unknown=$alive_rc watchdog_monitoring"
      exit 0
    fi
    alert "recovery_verified_nonterminal backup_alive_or_unknown=$alive_rc watchdog_arm_failed manual_review_required"
    exit 1
  fi
  if [[ $successor_failed -eq 1 || ( $watchdog_armed -eq 0 && "$(state_get watchdog_arm_failed)" == "true" ) ]]; then
    # Local successor_failed fact decides; state flag may have failed to
    # persist under the same write-failure cause (G-P1-2).
    # Leave the non-terminal marker: it blocks new batches (gate) and is the
    # discoverable record that no watchdog兜底 exists.
    alert "recovery_verified_nonterminal watchdog_arm_failed successor_failed=$successor_failed successors_stopped=$successors_stopped manual_marker_attempted manual_review_required"
    write_manual_marker watchdog_arm_failed FAILSAFE_TAKEOVER 1
    exit 1
  fi
  # Terminal transition must be verified before successors are stopped.
  pycommon state-transition --state "$STATE_FILE" --lock "$STATE_LOCK" \
    --nonce "$NONCE" --from FAILSAFE_TAKEOVER,RECOVERY_FAILED --to FAILED \
    --set "result=failsafe_takeover" --set "recovery_done=true" \
    --set "watchdog_arm_failed=false" \
    --set "updated_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)" >/dev/null 2>&1
  trans_rc=$?
  if [[ $trans_rc -eq 3 ]]; then
    phase="$(state_get phase)"
    case "$phase" in
      COMPLETING|PUBLISHED|FAILED) terminal_already "$phase" ;;
    esac
  fi
  if [[ $trans_rc -ne 0 || "$(state_get phase)" != "FAILED" ]]; then
    if ! active_successor_timer; then
      count="$(state_get watchdog_count)"
      if norm_uint "$count" 0 0 180 && [[ $NORM_UINT -lt $MAX_WATCHDOG ]]; then
        unit="shangqing-backup-failsafe-$BATCH_ID-watchdog$((NORM_UINT + 1))"
        create_successor_timer "$unit" || true
      fi
    fi
    if active_successor_timer; then successor_state="$ACTIVE_SUCCESSOR"; else successor_state="none"; fi
    alert "terminal_transition_failed rc=$trans_rc successor_failed=$successor_failed watchdog_armed=$watchdog_armed successors_stopped=$successors_stopped successor_timer_active=$successor_state manual_review_required"
    write_manual_marker terminal_transition_failed FAILSAFE_TAKEOVER 1
    exit 1
  fi
  if ! stop_successors; then
    alert "terminal_stop_successors_unverified successors_stopped=0 manual_review_required"
    write_manual_marker terminal_stop_successors_unverified FAILED 1
    exit 1
  fi
  clear_manual_marker
  log "takeover_recovery_complete"
  exit 0
fi

# Recovery failed: keep takeover fact, mark RECOVERY_FAILED, arm bounded retry.
retry="$(state_get retry_count)"
if norm_uint "$retry" 0 0 999999; then retry="$NORM_UINT"; else retry=0; fi
pycommon state-transition --state "$STATE_FILE" --lock "$STATE_LOCK" \
  --nonce "$NONCE" --from FAILSAFE_TAKEOVER,RECOVERY_FAILED --to RECOVERY_FAILED \
  --set "result=recovery_failed" --set "retry_count=$retry" \
  --set "updated_at=$(date -u +%Y-%m-%dT%H:%M:%SZ)" >/dev/null 2>&1
trans_rc=$?
if [[ $trans_rc -ne 0 ]]; then
  alert "recovery_failed_transition_failed rc=$trans_rc successor_failed=$successor_failed watchdog_armed=$watchdog_armed successors_stopped=$successors_stopped manual_review_required"
  write_manual_marker recovery_failed_transition_failed FAILSAFE_TAKEOVER 1
  exit 1
fi
write_summary recovery_failed recovery_failed RECOVERY_FAILED || true
alert "recovery_failed retry=$retry successor_armed=$watchdog_armed"
next=$((retry + 1))
pycommon state-update --state "$STATE_FILE" --lock "$STATE_LOCK" \
  --nonce "$NONCE" --from RECOVERY_FAILED --set "retry_count=$next" >/dev/null 2>&1 \
  || { alert "retry_count_record_failed manual_review_required"
       write_manual_marker retry_count_record_failed RECOVERY_FAILED 1; }
# Repeating successor refires for the bounded retry; budget was consumed
# at ensure_successor time. No successor = explicit manual marker.
if [[ $successor_failed -eq 1 ]]; then
  if active_successor_timer; then
    alert "retry_successor_failed successor_timer_active=$ACTIVE_SUCCESSOR successors_stopped=$successors_stopped manual_review_required"
  else
    alert "retry_no_successor successor_timer_active=none successors_stopped=$successors_stopped manual_review_required"
  fi
fi
exit 1
