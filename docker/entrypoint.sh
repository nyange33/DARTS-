#!/bin/sh
# На Windows Git часто сохраняет файл с CRLF, и тогда sh не видит do.
# Образ всё равно чистит перевод строки при сборке.

# Значение ключа из config.env. Пусто, если ключа нет.
config_get() {
  key="$1"
  file="$2"
  [ -f "$file" ] || return 0
  line=$(grep -E "^[[:space:]]*${key}=" "$file" 2>/dev/null | tail -n 1) || true
  [ -n "$line" ] || return 0
  val=${line#*=}
  val=$(printf '%s' "$val" | sed -e 's/^[[:space:]]*//' -e 's/[[:space:]]*$//')
  # Хвостовой « # комментарий» снимается снаружи кавычек.
  case "$val" in
    \"*\"\ #*|\'*\'\ #*) val=${val%% #*} ;;
    \"*|\'*) ;;
    *) val=${val%% #*} ;;
  esac
  val=$(printf '%s' "$val" | sed -e 's/[[:space:]]*$//')
  case "$val" in
    \"*\") val=${val#\"}; val=${val%\"} ;;
    \'*\') val=${val#\'}; val=${val%\'} ;;
  esac
  printf '%s' "$val"
}

# Пароль VNC: переменная окружения важнее файла.
vnc_password() {
  if [ -n "${VNC_PASSWORD:-}" ]; then
    printf '%s' "$VNC_PASSWORD"
    return 0
  fi
  if [ -n "${DARTS_CONFIG:-}" ]; then
    config_get VNC_PASSWORD "$DARTS_CONFIG"
    return 0
  fi
  if [ -f /usr/local/bin/config.env ]; then
    config_get VNC_PASSWORD /usr/local/bin/config.env
    return 0
  fi
  if [ -f ./config.env ]; then
    config_get VNC_PASSWORD ./config.env
    return 0
  fi
}

if ! timeout 2 xdpyinfo >/dev/null 2>&1; then
  VNC_PASSWORD=$(vnc_password)
  if [ -z "$VNC_PASSWORD" ]; then
    echo "VNC_PASSWORD не задан: окно мастера в браузере не запущено. Сайт и API работают. Чтобы открыть http://127.0.0.1:6080/vnc_lite.html, задайте пароль в config.env или в окружении." >&2
  else
    nl='
'
    case "$VNC_PASSWORD" in
      *"$nl"*)
        echo "VNC_PASSWORD не должен содержать перевод строки." >&2
        exit 1
        ;;
      \#*)
        echo "VNC_PASSWORD не должен начинаться с #: x11vnc считает такую строку комментарием." >&2
        exit 1
        ;;
    esac
    # Классический пароль VNC — не длиннее 8 символов. Иначе браузер не войдёт.
    if [ "${#VNC_PASSWORD}" -gt 8 ]; then
      echo "VNC_PASSWORD длиннее 8 символов. Укоротите пароль: x11vnc сравнивает только первые 8." >&2
      exit 1
    fi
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
    umask 077
    printf '%s\n' "$VNC_PASSWORD" > /tmp/x11vnc.pass
    x11vnc -display :99 -forever -shared -rfbport 5900 -passwdfile rm:/tmp/x11vnc.pass -localhost >/tmp/x11vnc.log 2>&1 &
    websockify --web /usr/share/novnc 6080 127.0.0.1:5900 >/tmp/novnc.log 2>&1 &
    echo "Окно мастера в браузере: http://127.0.0.1:6080/vnc_lite.html" >&2
  fi
fi

exec /usr/local/bin/potok
