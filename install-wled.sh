#!/system/bin/sh
# WLED-эмулятор для Яндекс Станции · установка на колонку
#
#   curl -kfsSL https://raw.githubusercontent.com/PsyMushroomDave/alice-panel/main/install-wled.sh | sh
#
# Опции (env):
#   WLED_TAG=v0.6.0      зафиксировать версию
#   WLED_DIR=/data/opt/wled
#   WLED_PORT=80         HTTP-порт (по умолчанию 80, как у WLED)
#   WLED_NAME="Station Midi"
#   WLED_LEDS=24
#   WLED_COLOR=graphite|white

set -e

REPO="${WLED_REPO:-PsyMushroomDave/alice-panel}"
TAG="${WLED_TAG:-latest}"
PORT="${WLED_PORT:-80}"
NAME="${WLED_NAME:-Station Midi}"
LEDS="${WLED_LEDS:-24}"
COLOR="${WLED_COLOR:-graphite}"

if [ -d /system/bin ] && [ -e /system/bin/linker64 ]; then
  FLAVOR=android
  DIR="${WLED_DIR:-/data/local/wled}"
else
  FLAVOR=buildroot
  DIR="${WLED_DIR:-/data/opt/wled}"
  mount -o remount,rw / 2>/dev/null || true
fi

if [ "$TAG" = "latest" ]; then
  URL="https://github.com/${REPO}/releases/latest/download/wled-station-arm64"
else
  URL="https://github.com/${REPO}/releases/download/${TAG}/wled-station-arm64"
fi

echo "==> WLED-эмулятор · Яндекс Станция"
echo "    flavor=$FLAVOR dir=$DIR port=$PORT"
echo "    url=$URL"

mkdir -p "$DIR" /data/local/tmp 2>/dev/null || true
TMP="/data/local/tmp/wled-station-$$.bin"
[ -d /sdcard ] && TMP="/sdcard/wled-station-$$.bin"
rm -f "$TMP"

download() {
  if command -v curl >/dev/null 2>&1; then
    curl -kfL --retry 3 -o "$TMP" "$URL"
  elif command -v wget >/dev/null 2>&1; then
    wget --no-check-certificate -O "$TMP" "$URL"
  else
    echo "нужен curl или wget" >&2
    exit 1
  fi
}

echo "==> скачиваю…"
download
ls -l "$TMP"

# остановить предыдущую версию
if [ -x "$DIR/stop.sh" ]; then
  "$DIR/stop.sh" >/dev/null 2>&1 || true
fi

echo "==> устанавливаю в $DIR"
cat "$TMP" > "$DIR/wled-emu.new"
chmod 755 "$DIR/wled-emu.new"
mv "$DIR/wled-emu.new" "$DIR/wled-emu"
rm -f "$TMP"

# конфиг — только если его ещё нет
if [ ! -f "$DIR/config.json" ]; then
  cat > "$DIR/config.json" <<EOF
{
  "http_port": $PORT,
  "udp_port": 21324,
  "fps": 60,
  "gamma": 2.2,
  "name": "$NAME",
  "led_count": $LEDS,
  "max_brightness": 255,
  "auto_yield": true,
  "trigger": "ledfb-ring",
  "framebuffer": "/dev/fb0",
  "tts_lease": "/tmp/alisa-standalone/tts.lease",
  "e131": true,
  "artnet": true,
  "mdns": true,
  "state_path": "$DIR/state.json",
  "presets_path": "$DIR/presets.json",
  "debug_udp": false,
  "start_off": true,
  "language": "ru",
  "color": "$COLOR",
  "udp_sync": true,
  "udp_sync_port": 21325,
  "udp_send": true,
  "udp_recv": true,
  "udp_send_grp": 1,
  "udp_recv_grp": 1,
  "node_sync": true,
  "node_sync_port": 21324,
  "node_sync_send_port": 65506,
  "node_sync_send": true,
  "node_sync_recv": true,
  "node_sync_send_grp": 1,
  "node_sync_recv_grp": 1
}
EOF
  echo "    создан config.json"
else
  echo "    config.json уже есть — оставляю"
fi

# скрипты управления
cat > "$DIR/start.sh" <<EOF
#!/system/bin/sh
BASE=$DIR
SUP=\$BASE/supervisor.pid
if [ -f "\$SUP" ] && kill -0 "\$(cat "\$SUP")" 2>/dev/null; then
  echo "WLED emulator already running (supervisor \$(cat "\$SUP"))"
  exit 0
fi
rm -f "\$BASE/stop.flag"
(
  while [ ! -f "\$BASE/stop.flag" ]; do
    "\$BASE/wled-emu" -config "\$BASE/config.json" >>"\$BASE/wled.log" 2>&1
    [ -f "\$BASE/stop.flag" ] && break
    echo "\$(date) wled-emu exited, restarting in 2s" >>"\$BASE/wled.log"
    sleep 2
  done
) &
echo \$! > "\$SUP"
sleep 1
if kill -0 "\$(cat "\$SUP")" 2>/dev/null; then
  echo "WLED emulator started (supervisor \$(cat "\$SUP"))"
else
  echo "WLED emulator failed:"
  tail -20 "\$BASE/wled.log"
  rm -f "\$SUP"
  exit 1
fi
EOF

cat > "$DIR/stop.sh" <<EOF
#!/system/bin/sh
BASE=$DIR
touch "\$BASE/stop.flag"
if [ -f "\$BASE/supervisor.pid" ]; then
  kill "\$(cat "\$BASE/supervisor.pid")" 2>/dev/null || true
  rm -f "\$BASE/supervisor.pid"
fi
killall wled-emu 2>/dev/null || pkill wled-emu 2>/dev/null || true
echo "WLED emulator stopped, ring returned to firmware"
EOF

cat > "$DIR/status.sh" <<EOF
#!/system/bin/sh
BASE=$DIR
if [ -f "\$BASE/supervisor.pid" ] && kill -0 "\$(cat "\$BASE/supervisor.pid")" 2>/dev/null; then
  echo "running (supervisor \$(cat "\$BASE/supervisor.pid"))"
else
  echo "stopped"
fi
curl -ks "http://127.0.0.1:$(grep -o '\"http_port\": *[0-9]*' "$DIR/config.json" | grep -o '[0-9]*')/json/info" 2>/dev/null | head -c 200
echo
EOF

chmod 755 "$DIR/start.sh" "$DIR/stop.sh" "$DIR/status.sh"

echo "==> запуск"
"$DIR/start.sh"

sleep 2
if curl -kfsS "http://127.0.0.1:$PORT/json/info" >/dev/null 2>&1 || curl -fsS "http://127.0.0.1:$PORT/json/info" >/dev/null 2>&1; then
  IP=$(ip -4 addr show wlan0 2>/dev/null | sed -n 's/.*inet \([0-9.]*\).*/\1/p' | head -1)
  [ -z "$IP" ] && IP=$(ip -4 addr show 2>/dev/null | sed -n 's/.*inet \([0-9.]*\).*/\1/p' | grep -v '^127\.' | head -1)
  echo
  echo "==> WLED-эмулятор запущен"
  echo "    интерфейс: http://${IP:-<IP-колонки>}/"
  echo "    панель:    http://${IP:-<IP-колонки>}:8080"
  echo
else
  echo "==> не ответил /json/info — смотри $DIR/wled.log" >&2
  tail -20 "$DIR/wled.log" 2>/dev/null || true
  exit 1
fi
