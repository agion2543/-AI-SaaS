#!/usr/bin/env bash
set -euo pipefail
umask 077

APP_DIR="${APP_DIR:-/opt/ai-saas}"
SYSTEMCTL_BIN="${SYSTEMCTL_BIN:-systemctl}"
SYSTEMD_UNIT_DIR="${SYSTEMD_UNIT_DIR:-/etc/systemd/system}"
BACKUP_DIR="${BACKUP_DIR:-/var/backups/shangqing}"
OPS_STATE_DIR="${OPS_STATE_DIR:-/var/lib/shangqing-ops}"
AGE_CONFIG_DIR="${AGE_CONFIG_DIR:-/root/.config/shangqing}"
OPS_ENV_FILE="${OPS_ENV_FILE:-/etc/shangqing-ops.env}"

if [[ "${SHANGQING_TEST_MODE:-}" != "1" && "$(id -u)" -ne 0 ]]; then
  echo "install-trial-ops must run as root" >&2
  exit 1
fi
for bin in age age-keygen curl mysqldump mysql "$SYSTEMCTL_BIN" python3 flock; do
  command -v "$bin" >/dev/null || { echo "missing required command: $bin" >&2; exit 1; }
done

chmod 700 \
  "$APP_DIR/scripts/shangqing-backup.sh" \
  "$APP_DIR/scripts/shangqing-backup-failsafe.sh" \
  "$APP_DIR/scripts/shangqing-backup-common.py" \
  "$APP_DIR/scripts/shangqing-healthcheck.sh" \
  "$APP_DIR/scripts/shangqing-restore-drill.sh"
install -d -m 700 "$BACKUP_DIR" "$OPS_STATE_DIR" "$OPS_STATE_DIR/failsafe" "$AGE_CONFIG_DIR" "$SYSTEMD_UNIT_DIR"
if [[ ! -e "$OPS_ENV_FILE" ]]; then
  printf '%s\n' '# Optional: ALERT_WEBHOOK_URL=https://example.invalid/hook' > "$OPS_ENV_FILE"
  chmod 600 "$OPS_ENV_FILE"
fi

for unit in \
  shangqing-backup.service shangqing-backup.timer \
  shangqing-healthcheck.service shangqing-healthcheck.timer \
  shangqing-restore-drill.service shangqing-restore-drill.timer; do
  install -m 644 "$APP_DIR/deploy/trial/$unit" "$SYSTEMD_UNIT_DIR/$unit"
done

"$SYSTEMCTL_BIN" daemon-reload
"$SYSTEMCTL_BIN" enable --now \
  shangqing-backup.timer \
  shangqing-healthcheck.timer \
  shangqing-restore-drill.timer

"$APP_DIR/scripts/shangqing-backup.sh"
# No-anchor drill caps at incomplete (exit 3) by design; that is the expected
# structural check result, not an install failure. Other exits still fail.
drill_rc=0
"$APP_DIR/scripts/shangqing-restore-drill.sh" || drill_rc=$?
if [[ $drill_rc -ne 0 && $drill_rc -ne 3 ]]; then
  echo "restore drill failed during install: exit=$drill_rc" >&2
  exit "$drill_rc"
fi
"$APP_DIR/scripts/shangqing-healthcheck.sh"
echo "Trial backup, restore drill and health monitoring installed."
