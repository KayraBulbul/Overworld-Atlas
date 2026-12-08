#!/bin/sh
set -eu

BACKUP_DIR="${BACKUP_DIR:-/backups}"
RETENTION_DAYS="${BACKUP_RETENTION_DAYS:-7}"
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
TMP_FILE="${BACKUP_DIR}/.overworld_atlas_${STAMP}.sql.gz.tmp"
OUT_FILE="${BACKUP_DIR}/overworld_atlas_${STAMP}.sql.gz"

mkdir -p "${BACKUP_DIR}"

pg_dump --no-owner --no-acl "${DATABASE_URL}" | gzip -9 > "${TMP_FILE}"
mv "${TMP_FILE}" "${OUT_FILE}"

# Prune local backups older than RETENTION_DAYS to keep disk usage minimal.
find "${BACKUP_DIR}" -type f -name 'overworld_atlas_*.sql.gz' -mtime +"${RETENTION_DAYS}" -delete

# Optional off-box upload hook (e.g. Cloudflare R2 via rclone or awscli on the host).
if [ -n "${BACKUP_UPLOAD_CMD:-}" ]; then
  BACKUP_FILE="${OUT_FILE}" sh -c "${BACKUP_UPLOAD_CMD}"
fi

printf 'backup completed: %s\n' "${OUT_FILE}"
