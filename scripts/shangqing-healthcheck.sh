#!/usr/bin/env bash
set -uo pipefail
umask 077

BASE_URL="${HEALTH_BASE_URL:-http://127.0.0.1}"
STATE_DIR="${HEALTH_STATE_DIR:-/var/lib/shangqing-ops}"
STATE_FILE="$STATE_DIR/health-state"
SIGNATURE_FILE="$STATE_DIR/health-failure-signature"
ALERT_FILE="$STATE_DIR/ALERT"
ALERT_LOG="$STATE_DIR/alert.log"
OPS_ENV_FILE="${OPS_ENV_FILE:-/etc/shangqing-ops.env}"

mkdir -p "$STATE_DIR"
chmod 700 "$STATE_DIR"

failures=()
for path in /health /ready; do
  if ! curl -fsS --max-time 5 "$BASE_URL$path" >/dev/null 2>&1; then
    failures+=("$path")
  fi
done
for unit in saas-server nginx mysql; do
  if command -v systemctl >/dev/null && ! systemctl is-active --quiet "$unit"; then
    failures+=("service:$unit")
  fi
done
disk_used="$(df -P / | awk 'NR==2 {gsub(/%/, "", $5); print $5}')"
if [[ "$disk_used" =~ ^[0-9]+$ ]] && ((disk_used > 85)); then
  failures+=("disk:${disk_used}%")
fi
backup_dir="${BACKUP_DIR:-/var/backups/shangqing}"
newest_backup="$(find "$backup_dir" -maxdepth 1 -type f -name '*.sql.age' -printf '%T@\n' 2>/dev/null | sort -nr | head -n 1)"
if [[ -z "$newest_backup" ]]; then
  failures+=("backup:missing")
else
  backup_age=$(( $(date +%s) - ${newest_backup%.*} ))
  if ((backup_age > 129600)); then
    # Bucket stale age so the same condition does not re-alert every run
    # merely because the seconds counter changed.
    failures+=("backup:stale-over-36h")
  fi
fi

if [[ -f "$STATE_DIR/backup-failsafe-status" ]] && grep -qx 'status=manual_review' "$STATE_DIR/backup-failsafe-status" 2>/dev/null; then
  failures+=("backup-failsafe:manual-review")
fi
previous="unknown"
[[ -r "$STATE_FILE" ]] && previous="$(cat "$STATE_FILE")"
previous_signature=""
[[ -r "$SIGNATURE_FILE" ]] && previous_signature="$(cat "$SIGNATURE_FILE")"

webhook_status="not_configured"
load_webhook() {
  ALERT_WEBHOOK_URL=""
  if [[ -r "$OPS_ENV_FILE" ]]; then
    local mode
    mode="$(stat -c %a "$OPS_ENV_FILE" 2>/dev/null || echo unknown)"
    if [[ "$mode" != "600" ]]; then
      webhook_status="not_configured_ops_env_not_600"
      return
    fi
    # Optional operator-owned webhook; the file must be mode 600 because a
    # webhook URL can be a secret. Never print its value.
    # shellcheck disable=SC1090
    source "$OPS_ENV_FILE"
  fi
  if [[ -n "${ALERT_WEBHOOK_URL:-}" ]]; then
    webhook_status="configured"
  fi
}

notify() {
  local message="$1"
  load_webhook
  if [[ "$webhook_status" == "configured" ]]; then
    local payload
    payload="$(printf '%s' "$message" | sed 's/\\/\\\\/g; s/"/\\"/g')"
    if curl -fsS --max-time 5 -H 'Content-Type: application/json' \
      --data "{\"text\":\"$payload\"}" "$ALERT_WEBHOOK_URL" >/dev/null 2>&1; then
      webhook_status="sent"
    else
      webhook_status="send_failed"
    fi
  fi
  local line="$message webhook=$webhook_status"
  logger -t shangqing-healthcheck "$line" 2>/dev/null || true
  printf '%s\n' "$line" >> "$ALERT_LOG"
  chmod 600 "$ALERT_LOG" 2>/dev/null || true
  echo "$line"
}

if ((${#failures[@]})); then
  signature="${failures[*]}"
  message="ALERT shangqing healthcheck failed: $signature at $(date -Is)"
  printf '%s\n' "$message" > "$ALERT_FILE"
  chmod 600 "$ALERT_FILE"
  printf 'failed\n' > "$STATE_FILE"
  printf '%s\n' "$signature" > "$SIGNATURE_FILE"
  chmod 600 "$STATE_FILE" "$SIGNATURE_FILE" 2>/dev/null || true
  if [[ "$previous" != "failed" || "$previous_signature" != "$signature" ]]; then
    notify "$message"
  else
    # Same failure signature: local ALERT file stays current, but do not
    # append duplicate log lines or resend the webhook.
    echo "$message (deduplicated)"
  fi
  exit 1
fi

printf 'ok\n' > "$STATE_FILE"
rm -f "$ALERT_FILE" "$SIGNATURE_FILE"
if [[ "$previous" == "failed" ]]; then
  notify "RECOVERED shangqing healthcheck passed at $(date -Is)"
else
  echo "OK shangqing healthcheck passed at $(date -Is)"
fi
