#!/usr/bin/env bash
# Деплой WLED-эмулятора на колонку по SSH.
#
#   WLED_HOST=192.168.1.104 WLED_PORT=2222 WLED_KEY=~/.ssh/id_ed25519 ./deploy.sh
#
# По умолчанию: root@192.168.1.104:2222, ключ из ssh-agent/~/.ssh/config.
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"

HOST="${WLED_HOST:-192.168.1.104}"
PORT="${WLED_PORT:-2222}"
USER_NAME="${WLED_USER:-root}"
KEY="${WLED_KEY:-}"
DIR="${WLED_DIR:-/data/opt/wled}"

SSH_OPTS="-o BatchMode=yes -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -o LogLevel=ERROR -p $PORT"
[ -n "$KEY" ] && SSH_OPTS="$SSH_OPTS -i $KEY"
SSH="ssh $SSH_OPTS ${USER_NAME}@${HOST}"

echo "==> сборка"
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o /tmp/wled-emu "$HERE"

echo "==> деплой на ${USER_NAME}@${HOST}:${DIR}"
$SSH "$DIR/stop.sh >/dev/null 2>&1 || true"
cat /tmp/wled-emu | $SSH "cat > $DIR/wled-emu.new && chmod 755 $DIR/wled-emu.new && mv $DIR/wled-emu.new $DIR/wled-emu"
$SSH "$DIR/start.sh"
echo "==> готово: http://${HOST}/"
