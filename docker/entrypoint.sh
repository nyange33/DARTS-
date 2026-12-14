#!/bin/sh
i=0
while [ "$i" -lt 30 ]; do
  /usr/local/bin/potok
  code=$?
  i=$((i + 1))
  echo "Поток остановился (${code}), повтор ${i}" >&2
  sleep 2
done
exit 1
