#!/usr/bin/env bash
set -uo pipefail
umask 077

BASE_URL="${HEALTH_BASE_URL:-http://127.0.0.1}"
STATE_DIR="${HEALTH_STATE_DIR:-/var/lib/shangqing-ops}"
STATE_FILE="$STATE_DIR/health-state"
ALERT_FILE="$STATE_DIR/ALERT"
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
    failures+=("backup:stale-${backup_age}s")
  fi
fi

previous="unknown"
[[ -r "$STATE_FILE" ]] && previous="$(cat "$STATE_FILE")"

notify() {
  local message="$1"
  logger -t shangqing-healthcheck "$message" 2>/dev/null || true
  echo "$message"
  if [[ -r "$OPS_ENV_FILE" ]]; then
    # Optional operator-owned webhook; no paid service is assumed. The file
    # must be root-owned and mode 600 because a webhook URL can be a secret.
    # shellcheck disable=SC1090
    source "$OPS_ENV_FILE"
  fi
  if [[ -n "${ALERT_WEBHOOK_URL:-}" ]]; then
    curl -fsS --max-time 5 -H 'Content-Type: application/json' \
      --data "{\"text\":\"$message\"}" "$ALERT_WEBHOOK_URL" >/dev/null || true
  fi
}

if ((${#failures[@]})); then
  message="ALERT shangqing healthcheck failed: ${failures[*]} at $(date -Is)"
  printf '%s\n' "$message" > "$ALERT_FILE"
  chmod 600 "$ALERT_FILE"
  printf 'failed\n' > "$STATE_FILE"
  if [[ "$previous" != "failed" ]]; then
    notify "$message"
  else
    echo "$message"
  fi
  exit 1
fi

printf 'ok\n' > "$STATE_FILE"
rm -f "$ALERT_FILE"
if [[ "$previous" == "failed" ]]; then
  notify "RECOVERED shangqing healthcheck passed at $(date -Is)"
else
  echo "OK shangqing healthcheck passed at $(date -Is)"
fi
