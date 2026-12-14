#!/bin/sh
# Копия базы и подсказка для каталога загрузок.
# Запускать из каталога deploy, когда compose уже поднят:
#   sh backup.sh
set -eu
cd "$(dirname "$0")"
umask 077
stamp=$(date -u +%Y%m%dT%H%M%SZ)
mkdir -p backups
chmod 700 backups
docker compose exec -T postgres \
  sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --no-owner' \
  > "backups/darts-${stamp}.sql"
chmod 600 "backups/darts-${stamp}.sql"
echo "База сохранена: backups/darts-${stamp}.sql"
echo "Снимки лежат в томе darts_uploads. Их копия:"
echo "  docker run --rm -v darts_uploads:/data -v \"$(pwd)/backups\":/out alpine tar czf /out/uploads-${stamp}.tgz -C /data ."
