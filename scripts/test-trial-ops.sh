#!/usr/bin/env bash
# Synthetic healthcheck test: stubbed curl/systemctl, no network, no real
# webhook. Verifies local alert log, signature dedupe and webhook labelling.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
mkdir -p "$TMP/bin" "$TMP/state" "$TMP/backups"
touch "$TMP/backups/fresh.sql.age"

cat > "$TMP/bin/systemctl" <<'EOS'
#!/usr/bin/env bash
exit 0
EOS
cat > "$TMP/bin/curl" <<'EOS'
#!/usr/bin/env bash
# Health probes fail while $TMP/health-down exists; webhook posts are counted.
for arg in "$@"; do
  case "$arg" in
    *example.invalid*) echo webhook >> "$WEBHOOK_COUNT_FILE"; exit 0 ;;
  esac
done
[[ -e "$HEALTH_DOWN_FILE" ]] && exit 22
exit 0
EOS
chmod +x "$TMP/bin/systemctl" "$TMP/bin/curl"

run_healthcheck() {
  PATH="$TMP/bin:$PATH" \
  HEALTH_STATE_DIR="$TMP/state" \
  BACKUP_DIR="$TMP/backups" \
  OPS_ENV_FILE="$TMP/ops.env" \
  HEALTH_DOWN_FILE="$TMP/health-down" \
  WEBHOOK_COUNT_FILE="$TMP/webhook-count" \
    bash "$ROOT/scripts/shangqing-healthcheck.sh"
}

# No webhook configured: failure is logged locally and labelled as such.
printf '# no webhook\n' > "$TMP/ops.env"
chmod 600 "$TMP/ops.env"
touch "$TMP/health-down"
run_healthcheck >/dev/null 2>&1 || true
grep -q 'webhook=not_configured' "$TMP/state/alert.log"
[[ "$(wc -l < "$TMP/state/alert.log")" -eq 1 ]]

# Same failure signature again: deduplicated, no new log line.
run_healthcheck >/dev/null 2>&1 || true
[[ "$(wc -l < "$TMP/state/alert.log")" -eq 1 ]]

# Recovery is logged once.
rm -f "$TMP/health-down"
run_healthcheck >/dev/null
grep -q 'RECOVERED.*webhook=not_configured' "$TMP/state/alert.log"
[[ "$(wc -l < "$TMP/state/alert.log")" -eq 2 ]]

# Configured (synthetic) webhook: sent once per signature, not per run.
printf 'ALERT_WEBHOOK_URL=https://example.invalid/hook\n' > "$TMP/ops.env"
chmod 600 "$TMP/ops.env"
touch "$TMP/health-down"
run_healthcheck >/dev/null 2>&1 || true
run_healthcheck >/dev/null 2>&1 || true
grep -q 'webhook=sent' "$TMP/state/alert.log"
[[ "$(wc -l < "$TMP/webhook-count")" -eq 1 ]]

bash -n "$ROOT/scripts/shangqing-backup.sh" "$ROOT/scripts/shangqing-restore-drill.sh"
grep -q 'backup-manifest-' "$ROOT/scripts/shangqing-backup.sh"
grep -q 'restore-drill-latest' "$ROOT/scripts/shangqing-restore-drill.sh"
grep -q 'duration_seconds' "$ROOT/scripts/shangqing-restore-drill.sh"
echo "trial ops synthetic test passed"
