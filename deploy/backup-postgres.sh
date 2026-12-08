#!/bin/sh
set -eu
set -o pipefail

BACKUP_DIR="${BACKUP_DIR:-/backups}"
RETENTION_COUNT="${BACKUP_RETENTION_COUNT:-7}"
STAMP="$(date -u +%Y%m%dT%H%M%SZ)"
TMP_FILE="${BACKUP_DIR}/.overworld_atlas_${STAMP}.sql.gz.tmp"
OUT_FILE="${BACKUP_DIR}/overworld_atlas_${STAMP}.sql.gz"

trap 'rm -f "${TMP_FILE}"' EXIT

mkdir -p "${BACKUP_DIR}"

pg_dump --no-owner --no-acl "${DATABASE_URL}" | gzip -9 > "${TMP_FILE}"

# Verify gzip integrity and non-empty SQL content before promoting or pruning.
gzip -t "${TMP_FILE}"
if [ "$(gzip -dc "${TMP_FILE}" | head -c 1 | wc -c)" -ne 1 ]; then
  printf 'backup failed: empty dump output\n' >&2
  exit 1
fi

mv "${TMP_FILE}" "${OUT_FILE}"

# Keep the newest RETENTION_COUNT valid backups regardless of wall-clock gaps.
KEEP_NEXT=$((RETENTION_COUNT + 1))
ls -1t "${BACKUP_DIR}"/overworld_atlas_*.sql.gz 2>/dev/null | tail -n +"${KEEP_NEXT}" | while IFS= read -r old_file; do
  rm -f "${old_file}"
done

printf 'backup completed: %s\n' "${OUT_FILE}"
