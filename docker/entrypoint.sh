#!/bin/sh
# На Windows Git часто сохраняет файл с CRLF, и тогда sh не видит do.
# Образ всё равно чистит перевод строки при сборке.

if ! timeout 2 xdpyinfo >/dev/null 2>&1; then
  unset XAUTHORITY
  export DISPLAY=:99
  Xvfb :99 -screen 0 1280x800x24 -ac >/tmp/xvfb.log 2>&1 &
  i=0
  while [ "$i" -lt 50 ]; do
    if xdpyinfo >/dev/null 2>&1; then
      break
    fi
    i=$((i + 1))
    sleep 0.1
  done
  x11vnc -display :99 -forever -shared -rfbport 5900 -nopw -localhost >/tmp/x11vnc.log 2>&1 &
  websockify --web /usr/share/novnc 6080 127.0.0.1:5900 >/tmp/novnc.log 2>&1 &
  echo "Окно мастера в браузере: http://127.0.0.1:6080/vnc_lite.html" >&2
fi

exec /usr/local/bin/potok
