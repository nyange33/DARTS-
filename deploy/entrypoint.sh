#!/bin/sh
# Том /data при первом создании получает владельца из образа (uid 8741).
# Если каталог чужой, сервер не стартует: иначе картинки писались бы от root.
set -eu
if [ "$(id -u)" = 0 ]; then
  mkdir -p /data/uploads
  chown -R darts:darts /data
  exec setpriv --reuid=darts --regid=darts --init-groups --inh-caps=-all /usr/local/bin/darts "$@"
fi
if [ ! -w /data ]; then
  echo "Каталог /data недоступен для записи пользователю darts (uid 8741)." >&2
  echo "Для уже созданного тома: docker compose exec -u root --entrypoint chown server -R 8741:8741 /data" >&2
  exit 1
fi
mkdir -p /data/uploads
exec /usr/local/bin/darts "$@"
