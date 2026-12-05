#!/usr/bin/env bash
set -euo pipefail
umask 077

APP_DIR="${APP_DIR:-/opt/ai-saas}"
ENV_FILE="${ENV_FILE:-$APP_DIR/.env}"
BACKUP_DIR="${BACKUP_DIR:-/var/backups/shangqing}"
IDENTITY_FILE="${AGE_IDENTITY_FILE:-/root/.config/shangqing/backup-identity.txt}"
RECIPIENTS_FILE="${AGE_RECIPIENTS_FILE:-/root/.config/shangqing/backup-recipients.txt}"
RETENTION_DAYS="${BACKUP_RETENTION_DAYS:-14}"

if [[ "$(id -u)" -ne 0 ]]; then
  echo "shangqing-backup must run as root" >&2
  exit 1
fi
for bin in age age-keygen mysqldump sha256sum; do
  command -v "$bin" >/dev/null || { echo "missing required command: $bin" >&2; exit 1; }
done
[[ -r "$ENV_FILE" ]] || { echo "environment file is not readable: $ENV_FILE" >&2; exit 1; }

dsn="$(sed -n 's/^MYSQL_DSN=//p' "$ENV_FILE" | tail -n 1 | tr -d '"')"
if [[ ! "$dsn" =~ ^([^:]+):([^@]+)@tcp\(([^:]+):([0-9]+)\)/([^?]+) ]]; then
  echo "MYSQL_DSN format is not supported by the trial backup script" >&2
  exit 1
fi
DB_USER="${BASH_REMATCH[1]}"
DB_PASSWORD="${BASH_REMATCH[2]}"
DB_HOST="${BASH_REMATCH[3]}"
DB_PORT="${BASH_REMATCH[4]}"
DB_NAME="${BASH_REMATCH[5]}"
unset dsn

install -d -m 700 "$(dirname "$IDENTITY_FILE")" "$BACKUP_DIR"
if [[ ! -s "$IDENTITY_FILE" ]]; then
  age-keygen -o "$IDENTITY_FILE" >/dev/null 2>&1
  chmod 600 "$IDENTITY_FILE"
  echo "Created trial backup identity at $IDENTITY_FILE; copy it offline before relying on backups."
fi
age-keygen -y "$IDENTITY_FILE" > "$RECIPIENTS_FILE.tmp"
chmod 600 "$RECIPIENTS_FILE.tmp"
mv "$RECIPIENTS_FILE.tmp" "$RECIPIENTS_FILE"

backup_output="$(
  DB_NAME="$DB_NAME" DB_USER="$DB_USER" DB_PASSWORD="$DB_PASSWORD" \
  DB_HOST="$DB_HOST" DB_PORT="$DB_PORT" BACKUP_DIR="$BACKUP_DIR" \
  AGE_RECIPIENTS_FILE="$RECIPIENTS_FILE" \
    bash "$APP_DIR/scripts/backup-mysql.sh"
)"
unset DB_PASSWORD
printf '%s\n' "$backup_output"
out="${backup_output##*Encrypted backup created: }"
[[ "$out" == "$BACKUP_DIR"/*.sql.age && -s "$out" ]] || {
  echo "backup script did not return a valid encrypted backup path" >&2
  exit 1
}

sha256sum "$out" > "$out.sha256"
chmod 600 "$out" "$out.sha256"

# Uploaded payment QR images are business data too. Encrypt them with the
# same recipient; an absent/empty uploads directory still produces a valid
# empty archive so restore expectations stay explicit.
uploads_out="$BACKUP_DIR/uploads-$(basename "$out" .sql.age).tar.age"
uploads_tmp="$(mktemp "$BACKUP_DIR/.uploads.XXXXXX.tmp")"
trap 'rm -f -- "$uploads_tmp"' EXIT
mkdir -p "$APP_DIR/uploads"
tar -C "$APP_DIR" -cf - uploads | age -R "$RECIPIENTS_FILE" > "$uploads_tmp"
[[ -s "$uploads_tmp" ]] || { echo "uploads backup is empty" >&2; exit 1; }
mv -n "$uploads_tmp" "$uploads_out"
[[ ! -e "$uploads_tmp" && -s "$uploads_out" ]] || { echo "refusing to overwrite uploads backup" >&2; exit 1; }
trap - EXIT
sha256sum "$uploads_out" > "$uploads_out.sha256"
chmod 600 "$uploads_out" "$uploads_out.sha256"

# Exportable off-machine custody manifest: filenames, sizes and checksums
# only. It never contains the age identity, database credentials or app
# secrets, so it can be copied with the ciphertext and re-verified offline.
manifest_out="$BACKUP_DIR/backup-manifest-$(basename "$out" .sql.age).txt"
manifest_tmp="$(mktemp "$BACKUP_DIR/.backup-manifest.XXXXXX.tmp")"
{
  printf 'format=shangqing-backup-manifest-v1\n'
  printf 'created_at=%s\n' "$(date -Is)"
  printf 'database_backup=%s\n' "$(basename "$out")"
  printf 'database_backup_bytes=%s\n' "$(stat -c %s "$out")"
  printf 'database_backup_sha256=%s\n' "$(cut -d' ' -f1 "$out.sha256")"
  printf 'uploads_backup=%s\n' "$(basename "$uploads_out")"
  printf 'uploads_backup_bytes=%s\n' "$(stat -c %s "$uploads_out")"
  printf 'uploads_backup_sha256=%s\n' "$(cut -d' ' -f1 "$uploads_out.sha256")"
  printf 'retention_days=%s\n' "$RETENTION_DAYS"
  printf 'off_machine_custody=not_automated_copy_ciphertext_manifest_and_checksums_off_machine_then_reverify_sha256\n'
  printf 'age_identity=store_separately_offline_never_with_backup\n'
} > "$manifest_tmp"
chmod 600 "$manifest_tmp"
mv -n "$manifest_tmp" "$manifest_out"
[[ ! -e "$manifest_tmp" && -s "$manifest_out" ]] || { echo "refusing to overwrite backup manifest" >&2; exit 1; }
cp "$manifest_out" "$BACKUP_DIR/backup-manifest-latest.txt"
chmod 600 "$manifest_out" "$BACKUP_DIR/backup-manifest-latest.txt"

# Keep at least the newest encrypted backup even if retention is misconfigured.
latest="$(find "$BACKUP_DIR" -maxdepth 1 -type f -name '*.sql.age' -printf '%T@ %p\n' | sort -nr | head -n 1 | cut -d' ' -f2-)"
while IFS= read -r old; do
  [[ "$old" == "$latest" ]] && continue
  rm -f -- "$old" "$old.sha256"
done < <(find "$BACKUP_DIR" -maxdepth 1 -type f -name '*.sql.age' -mtime +"$RETENTION_DAYS" -print)
find "$BACKUP_DIR" -maxdepth 1 -type f -name 'uploads-*.tar.age' -mtime +"$RETENTION_DAYS" \
  ! -name "$(basename "$uploads_out")" -delete
find "$BACKUP_DIR" -maxdepth 1 -type f -name 'uploads-*.tar.age.sha256' -mtime +"$RETENTION_DAYS" \
  ! -name "$(basename "$uploads_out").sha256" -delete
find "$BACKUP_DIR" -maxdepth 1 -type f -name 'backup-manifest-*.txt' -mtime +"$RETENTION_DAYS" \
  ! -name "$(basename "$manifest_out")" ! -name 'backup-manifest-latest.txt' -delete

echo "Trial encrypted backup ready: $out"
echo "Trial encrypted uploads backup ready: $uploads_out"
echo "Trial backup manifest ready: $manifest_out"
