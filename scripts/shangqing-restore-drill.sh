#!/usr/bin/env bash
set -euo pipefail
umask 077

BACKUP_DIR="${BACKUP_DIR:-/var/backups/shangqing}"
IDENTITY_FILE="${AGE_IDENTITY_FILE:-/root/.config/shangqing/backup-identity.txt}"
MYSQL_ADMIN_USER="${MYSQL_ADMIN_USER:-root}"
DRILL_DB="${RESTORE_DRILL_DB:-saas_restore_drill_$(date +%Y%m%d%H%M%S)}"
OPS_STATE_DIR="${OPS_STATE_DIR:-/var/lib/shangqing-ops}"
DRILL_LOG="$OPS_STATE_DIR/restore-drill.log"
DRILL_LATEST="$OPS_STATE_DIR/restore-drill-latest.txt"
drill_start_epoch="$(date +%s)"
drill_result="failed"
drill_detail="not_completed"
backup_name="unknown"

if [[ "$(id -u)" -ne 0 ]]; then
  echo "shangqing-restore-drill must run as root" >&2
  exit 1
fi
[[ "$DRILL_DB" =~ ^saas_restore_drill_[A-Za-z0-9_]+$ ]] || {
  echo "RESTORE_DRILL_DB must start with saas_restore_drill_" >&2
  exit 1
}
for bin in age mysql sha256sum; do
  command -v "$bin" >/dev/null || { echo "missing required command: $bin" >&2; exit 1; }
done
[[ -r "$IDENTITY_FILE" ]] || { echo "backup identity is not readable" >&2; exit 1; }

backup="${1:-}"
if [[ -z "$backup" ]]; then
  backup="$(find "$BACKUP_DIR" -maxdepth 1 -type f -name '*.sql.age' -printf '%T@ %p\n' | sort -nr | head -n 1 | cut -d' ' -f2-)"
fi
[[ -n "$backup" && -s "$backup" ]] || { echo "no encrypted backup found" >&2; exit 1; }
if [[ -s "$backup.sha256" ]]; then
  sha256sum -c "$backup.sha256" >/dev/null
fi

backup_name="$(basename "$backup")"
install -d -m 700 "$OPS_STATE_DIR"
record_drill() {
  local line
  local duration_seconds=$(( $(date +%s) - drill_start_epoch ))
  line="$(date -Is) result=$drill_result backup=$backup_name duration_seconds=$duration_seconds $drill_detail"
  printf '%s\n' "$line" >> "$DRILL_LOG"
  printf '%s\n' "$line" > "$DRILL_LATEST"
  chmod 600 "$DRILL_LOG" "$DRILL_LATEST" 2>/dev/null || true
}
tmp_sql="$(mktemp /tmp/shangqing-restore-drill.XXXXXX.sql)"
cleanup() {
  rm -f -- "$tmp_sql"
  mysql -u "$MYSQL_ADMIN_USER" -e "DROP DATABASE IF EXISTS \`$DRILL_DB\`;" >/dev/null 2>&1 || true
  record_drill || true
}
trap cleanup EXIT

age -d -i "$IDENTITY_FILE" -o "$tmp_sql" "$backup"
[[ -s "$tmp_sql" ]] || { echo "decrypted backup is empty" >&2; exit 1; }

mysql -u "$MYSQL_ADMIN_USER" -e "DROP DATABASE IF EXISTS \`$DRILL_DB\`; CREATE DATABASE \`$DRILL_DB\` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;"
mysql -u "$MYSQL_ADMIN_USER" "$DRILL_DB" < "$tmp_sql"

read -r table_count merchant_count order_count < <(
  mysql -u "$MYSQL_ADMIN_USER" -N -e "
    SELECT
      (SELECT COUNT(*) FROM information_schema.tables WHERE table_schema='$DRILL_DB'),
      (SELECT COUNT(*) FROM \`$DRILL_DB\`.merchants),
      (SELECT COUNT(*) FROM \`$DRILL_DB\`.orders);"
)
[[ "$table_count" -gt 0 ]] || { echo "restore drill produced no tables" >&2; exit 1; }
drill_result="passed"
drill_detail="tables=$table_count merchants=$merchant_count orders=$order_count drill_db_dropped=yes"

echo "Restore drill passed: backup=$(basename "$backup") tables=$table_count merchants=$merchant_count orders=$order_count duration_seconds=$(( $(date +%s) - drill_start_epoch )) drill_db=$DRILL_DB (dropped after check)"
echo "Restore drill record: $DRILL_LATEST"
