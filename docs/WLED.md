# WLED-эмулятор для Яндекс Станции

Полноценный WLED-совместимый контроллер для кольца из 24 RGB-светодиодов
Станции Миди (`cucumber-dvt2`). Работает поверх LED-контроллера AW21036 через
sysfs — **без перепрошивки** и легко удаляется.

Один статический бинарь `wled-station-arm64`, без зависимостей. Веб-морда
вшита в бинарь, конфиг — обычный JSON рядом.

---

## Что умеет

- **HTTP JSON API WLED**: `/json/info`, `/json/state`, `/json/effects`,
  `/json/palettes`, `/presets.json`, `/win` (веб-интерфейс)
- **Realtime UDP 21324**: WARLS, DRGB, DRGBW, DNRGB (SignalRGB, LedFx, Hyperion,
  Prismatik-мосты и т.п.)
- **E1.31 sACN** (порт 5568, multicast и unicast)
- **Art-Net** (порт 6454, ArtDmx + ArtPollReply)
- **mDNS**-анонс `_wled._tcp` — Home Assistant находит устройство сам
- **40 эффектов и 26 палитр**, 20 готовых пресетов
- Плавные переходы, гамма-коррекция и временной дизеринг для мягких фейдов
- **Автоуступка кольца Алисе**: эмулятор замечает голосовое взаимодействие,
  нативную анимацию прошивки и речь по TTS-lease, отдаёт подсветку и сам
  забирает кольцо обратно
- Переключатель «Питание» управляет владением кольцом: выключили — WLED
  погасил свои светодиоды и вернул кольцо Алисе

---

## Установка

По SSH (root) на колонке:

```sh
curl -kfsSL https://raw.githubusercontent.com/PsyMushroomDave/alice-panel/main/install-wled.sh | sh
```

`-k` обязателен: у системного curl на колонке нет CA-бандла.

Скрипт:
1. определит платформу (`/data/opt/wled` для buildroot, `/data/local/wled` для Android);
2. скачает `wled-station-arm64` из последнего релиза;
3. создаст `config.json` (если его ещё нет);
4. создаст `start.sh` / `stop.sh` / `status.sh`;
5. запустит эмулятор и проверит `/json/info`.

Ожидаемый вывод:

```text
==> WLED-эмулятор · Яндекс Станция
    flavor=buildroot dir=/data/opt/wled port=80
==> скачиваю…
==> устанавливаю в /data/opt/wled
    создан config.json
==> запуск
WLED emulator started (supervisor 4242)

==> WLED-эмулятор запущен
    интерфейс: http://192.168.1.104/
    панель:    http://192.168.1.104:8080
```

### Опции

| Переменная | По умолчанию | Что делает |
|---|---|---|
| `WLED_PORT` | `80` | HTTP-порт |
| `WLED_NAME` | `Station Midi` | Имя устройства в mDNS |
| `WLED_LEDS` | `24` | Количество LED в кольце |
| `WLED_COLOR` | `graphite` | Цвет корпуса для визуализации |
| `WLED_TAG` | `latest` | Зафиксировать версию |
| `WLED_DIR` | авто | Каталог установки |

Пример:

```sh
curl -kfsSL https://raw.githubusercontent.com/PsyMushroomDave/alice-panel/main/install-wled.sh | \
  WLED_PORT=80 WLED_COLOR=white sh
```

---

## Управление

```sh
/data/opt/wled/start.sh      # запустить
/data/opt/wled/status.sh     # состояние + JSON /json/info
/data/opt/wled/stop.sh       # остановить и вернуть кольцо прошивке
```

| Что | Где |
|---|---|
| Бинарь | `/data/opt/wled/wled-emu` |
| Конфиг | `/data/opt/wled/config.json` |
| Состояние | `/data/opt/wled/state.json` |
| Пресеты | `/data/opt/wled/presets.json` |
| Лог | `/data/opt/wled/wled.log` |

Порт **80**, поэтому панель (`:8080`) и WLED живут одновременно.

---

## Веб-интерфейс

`http://IP-колонки/` — тёмный интерфейс в стиле WLED:

- питание, яркость, эффект, скорость, интенсивность
- палитра и три цвета
- 20 пресетов
- вкладки **UDP Sync** и **Настройки** (порт, имя, LED, framebuffer, язык)
- визуализация кольца по контуру панели: 24 сегмента изгибаются на скруглениях

Панель `alice-panel` открывает эту же страницу во вкладке «Подсветка».

---

## Интеграции

### Home Assistant

Настройки → Устройства и службы → Добавить интеграцию → WLED.
Устройство должно найтись само как `WLED-60ecd8`; если нет — ввести IP колонки.

### SignalRGB / LedFx / Hyperion

Добавить WLED-устройство с IP колонки:

- SignalRGB / LedFx — UDP 21324 (DRGB);
- Hyperion — E1.31 (universe 1) или Art-Net.

### curl

```sh
# состояние
curl -s http://IP/json/state

# включить, яркость 180, сплошной цвет
curl -s -X POST http://IP/json/state -H 'Content-Type: application/json' \
  -d '{"on":true,"bri":180,"seg":[{"id":0,"fx":0,"col":[[255,150,40]]}]}'

# выключить (кольцо вернётся Алисе)
curl -s -X POST http://IP/json/state -H 'Content-Type: application/json' -d '{"on":false}'
```

---

## Конфиг

`config.json` создаётся при установке. Основные поля:

| Поле | Что |
|---|---|
| `http_port` | HTTP-порт (80) |
| `udp_port` | Realtime UDP (21324) |
| `fps` | Частота кадров (60) |
| `name`, `led_count` | Имя и число LED |
| `auto_yield` | Уступать кольцо Алисе |
| `trigger` | Триггер подсветки прошивки (`ledfb-ring`) |
| `framebuffer` | Кадровый буфер кольца (`/dev/fb0`) |
| `tts_lease` | Файл-аренда речи TTS |
| `e131`, `artnet`, `mdns` | Протоколы |
| `udp_sync`, `node_sync` | Группы синхронизации |
| `language` | `ru` / `en` |
| `color` | Цвет корпуса для визуализации |

После правки конфига:

```sh
/data/opt/wled/stop.sh && /data/opt/wled/start.sh
```

---

## Удаление

```sh
/data/opt/wled/stop.sh
rm -rf /data/opt/wled
```

Кольцо вернётся прошивке Алисы — никаких следов в системе не остаётся.

---

## Сборка

```bash
cd wled && ./build.sh     # → dist/wled-station-arm64 (и darwin для проверки)
```

Проверить локально (macOS):

```bash
./dist/wled-station-darwin-arm64 -config /tmp/wled.json
```
