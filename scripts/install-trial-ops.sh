#!/usr/bin/env bash
set -euo pipefail
umask 077

APP_DIR="${APP_DIR:-/opt/ai-saas}"

if [[ "$(id -u)" -ne 0 ]]; then
  echo "install-trial-ops must run as root" >&2
  exit 1
fi
for bin in age age-keygen curl mysqldump mysql systemctl python3 flock; do
  command -v "$bin" >/dev/null || { echo "missing required command: $bin" >&2; exit 1; }
done

chmod 700 \
  "$APP_DIR/scripts/shangqing-backup.sh" \
  "$APP_DIR/scripts/shangqing-backup-failsafe.sh" \
  "$APP_DIR/scripts/shangqing-backup-common.py" \
  "$APP_DIR/scripts/shangqing-healthcheck.sh" \
  "$APP_DIR/scripts/shangqing-restore-drill.sh"
install -d -m 700 /var/backups/shangqing /var/lib/shangqing-ops /var/lib/shangqing-ops/failsafe /root/.config/shangqing
if [[ ! -e /etc/shangqing-ops.env ]]; then
  printf '%s\n' '# Optional: ALERT_WEBHOOK_URL=https://example.invalid/hook' > /etc/shangqing-ops.env
  chmod 600 /etc/shangqing-ops.env
fi

for unit in \
  shangqing-backup.service shangqing-backup.timer \
  shangqing-healthcheck.service shangqing-healthcheck.timer \
  shangqing-restore-drill.service shangqing-restore-drill.timer; do
  install -m 644 "$APP_DIR/deploy/trial/$unit" "/etc/systemd/system/$unit"
done

systemctl daemon-reload
systemctl enable --now \
  shangqing-backup.timer \
  shangqing-healthcheck.timer \
  shangqing-restore-drill.timer

"$APP_DIR/scripts/shangqing-backup.sh"
"$APP_DIR/scripts/shangqing-restore-drill.sh"
"$APP_DIR/scripts/shangqing-healthcheck.sh"
echo "Trial backup, restore drill and health monitoring installed."
