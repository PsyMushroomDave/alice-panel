# Alice Panel + WLED — Яндекс Станция

Два независимых бинаря для **Яндекс Станции**, без Node, Docker и облака:

- **`alice-httpd`** — веб-панель: железо, прошивка, пакеты, терминал → `http://IP:8080`
- **`wled-station`** — WLED-совместимый контроллер кольца из 24 LED → `http://IP/`

Оба ставятся по SSH одной командой и работают одновременно.

Поддерживаются **Станция 1** (`tulip-d1`, Android) и **Станция Миди** (`cucumber-dvt2`, Buildroot/Quasar), а также другие aarch64-станции с root и SSH.

> **За основу панели взят проект [initialfox/yandex-station-1-panel](https://github.com/initialfox/yandex-station-1-panel)** — панель для Станции 1. Здесь добавлены поддержка Станции Миди (Buildroot/Quasar), живая статистика железа, официальные изображения колонки, обновлённый интерфейс в стиле WLED, а также **WLED-эмулятор кольца** с визуализацией по контуру корпуса.

![Обзор панели](docs/panel-overview.png)

---

## Что умеет

### Обзор
- Модель, железо и цвет корпуса (определяется автоматически по модели, без ручных настроек)
- Официальный рендер колонки в карточке устройства
- Прошивка Quasar: software / vendor / revision, APK, роли, spotter
- Живые метрики хоста: loadavg, RAM, ПЗУ (eMMC + `/data` `/system` `/cache`), uptime
- Сеть и доступ: Glagol, SSH (dropbear), ADB (если есть), locale / TZ

### Железо
- SoC, CPU и частоты, I2C-устройства, модули ядра, разделы, thermal, SELinux, locale

### Дисплей
- Инфо кадрового буфера (`fb0`): размер, bpp, screencap
- **Снимки экрана** через `screencap` — там, где он есть (Android / Станция 1)

![Дисплей](docs/panel-display-shot.png)

### Пакеты (apkg)
- Каталог с GitHub: [initialfox/yandex-station-repo](https://github.com/initialfox/yandex-station-repo)
- Установка в `/data/local/bin` (Android) или `/usr/local/bin` (buildroot)
- При установке панели ставится `apkg` + **zsh**
- В UI: список из remote `packages.json`, установка и удаление

![Пакеты](docs/panel-packages.png)

### Подсветка (WLED)
- Если на колонке отвечает WLED (`GET /json/info`), вкладка показывает **страницу WLED** во фрейме
- Ссылка «Открыть в новой вкладке», кнопка обновления, статус 24 LED / fps
- Визуализация кольца повторяет контур корпуса: 24 сегмента идут по кромке панели и **изгибаются на скруглениях**
- На Станции 1 без WLED остаётся старый режим `led_util` (анимации и встроенные `.led`-паттерны)

### WLED-эмулятор (второй бинарь)
- Полноценный WLED-совместимый контроллер для кольца Миди: `http://IP/`
- HTTP JSON API WLED, Realtime UDP 21324 (DRGB/WARLS/DNRGB), E1.31 sACN, Art-Net, mDNS
- 40 эффектов, 26 палитр, 20 пресетов, плавные переходы и гамма-коррекция
- Автоуступка кольца Алисе: голос, нативная анимация прошивки, TTS-lease
- Работает через sysfs поверх AW21036 — **без перепрошивки**, удаляется одной командой

![WLED-эмулятор](docs/panel-wled-ring.png)

### Что такое WLED-эмулятор и зачем он нужен

**WLED** — популярная открытая прошивка для адресных светодиодов (ленты, кольца, матрицы).
Её ставят на дешёвые платы ESP8266/ESP32, и после этого светодиодами можно управлять по Wi-Fi:
через веб-страницу, приложение, Home Assistant, SignalRGB, LedFx, Hyperion или простым
HTTP-запросом. WLED умеет эффекты, палитры, пресеты, синхронизацию между устройствами и
приём потокового цвета по сети (UDP 21324, E1.31, Art-Net).

**В чём проблема со Станцией.** У Миди уже есть кольцо из 24 RGB-светодиодов, но распоряжается
им прошивка Алисы: загорается на голос, показывает анимации, меняет цвет. Поставить туда
«настоящий» WLED нельзя — внутри не ESP-плата, а LED-контроллер AW21036, и доступа к нему
по сети нет.

**Что делает эмулятор.** Это обычная программа, которая запускается на самой колонке и
**притворяется WLED-контроллером**: отвечает на те же запросы, что и настоящий WLED, но рисует
не на «своей» ленте, а на реальном кольце Станции. Никакой перепрошивки и разборки — только
файл в `/data/opt/wled` и запущенный процесс.

**Что это даёт на практике:**

- **Home Assistant** видит колонку как обычную WLED-лампу: её можно включать, менять яркость
  и цвет, ставить в сцены и автоматизации («вечером — тёплый свет», «на музыку — радуга»).
- **SignalRGB, LedFx, Hyperion, Prismatik** могут гнать на кольцо цвет синхронно с музыкой или
  экраном — как на обычную RGB-подсветку.
- **Свои эффекты и пресеты**: 40 эффектов, 26 палитр, 20 готовых пресетов, плавные переходы,
  гамма-коррекция.
- **Управление откуда угодно**: приложение WLED, веб-страница `http://IP/`, `curl`, скрипты,
  расписания.
- **Синхронизация с другими устройствами WLED** (UDP Sync / Node Sync) — чтобы мигать в такт с ними.

**Алиса не страдает.** Эмулятор уступает кольцо, как только начинается голосовое взаимодействие,
анимация прошивки или речь TTS, и забирает его обратно, когда Алиса закончила. Кнопка «Питание»
в интерфейсе тоже возвращает кольцо прошивке.

**Кому это надо:** тем, кто хочет управлять подсветкой колонки из умного дома или с компьютера,
а не только голосом. Если вам достаточно «Алиса, включи свет» — эмулятор можно не ставить,
панель работает и без него.

**Удаляется одной командой** — `/data/opt/wled/stop.sh` и `rm -rf /data/opt/wled`, кольцо снова
полностью у Алисы.

### Терминал
- Веб-шелл в браузере (xterm + PTY), работает с клавиатуры телефона и ноутбука

![Терминал](docs/panel-terminal.png)

### Автообновление
- При открытии панель проверяет GitHub Releases
- Если есть новая версия — баннер и кнопка **Обновить**, которая сама переустанавливает панель

![Автообновление](docs/panel-update.png)

---

## Требования

- **root** на колонке
- **SSH** (dropbear) или ADB-доступ
- Колонка и компьютер в одной Wi-Fi/LAN

Как получить root на Станции 1 — в теме на 4PDA:
<https://4pda.to/forum/index.php?showtopic=1128279&view=findpost&p=145630158>

---

## Установка

### Одной командой (по SSH)

```sh
curl -kfsSL https://raw.githubusercontent.com/PsyMushroomDave/alice-panel/main/install.sh | sh
```

`-k` обязателен: в системе колонки нет CA-бандла, обычный curl не проверит сертификат.

Скрипт сам:
1. определит платформу (Android / Buildroot);
2. скачает последний релиз с GitHub;
3. распакует в `/data/local/alice-panel` или `/usr/local/alice-panel`;
4. подставит профиль железа под вашу модель;
5. поставит `apkg` и `zsh`, если их нет;
6. запустит панель и напишет адрес.

В конце вы увидите примерно такое:

```text
==> панель запущена
    открой в браузере (та же Wi‑Fi, что и колонка):
    http://192.168.1.116:8080
```

### WLED-эмулятор

```sh
curl -kfsSL https://raw.githubusercontent.com/PsyMushroomDave/alice-panel/main/install-wled.sh | sh
```

Ставит `wled-station-arm64` в `/data/opt/wled` (или `/data/local/wled`), создаёт
`config.json`, `start.sh` / `stop.sh` / `status.sh`, запускает и проверяет `/json/info`.

Подробно: [docs/WLED.md](docs/WLED.md)

### Параметры установки

| Переменная | По умолчанию | Что делает |
|---|---|---|
| `PANEL_TAG` | `latest` | Зафиксировать версию, например `v0.6.0` |
| `PANEL_COLOR` | авто | Цвет корпуса: `graphite` или `white` |
| `PANEL_PROFILE` | авто | Путь к своему `station-profile.json` |
| `PANEL_REPO` | `PsyMushroomDave/alice-panel` | Другой репозиторий релизов |
| `PANEL_LISTEN` | `0.0.0.0:8080` | Адрес и порт панели |
| `PANEL_PREFIX` | авто | Каталог установки |
| `PANEL_BINDIR` | авто | Каталог для `apkg` / `zsh` |

Пример:

```sh
curl -kfsSL https://raw.githubusercontent.com/PsyMushroomDave/alice-panel/main/install.sh | \
  PANEL_TAG=v0.6.0 PANEL_COLOR=white sh
```

### Установка из архива вручную

1. Скачайте `alice-panel-station.tar` из [Releases](https://github.com/PsyMushroomDave/alice-panel/releases).
2. Залейте на колонку:

```sh
# Android (Станция 1)
mkdir -p /data/local/alice-panel && cd /data/local/alice-panel
tar -xf /sdcard/alice-panel-station.tar

# Buildroot (Миди)
mkdir -p /usr/local/alice-panel && cd /usr/local/alice-panel
tar -xf /data/local/tmp/alice-panel-station.tar
```

3. Запустите:

```sh
sh start.sh
curl -s http://127.0.0.1:8080/api/health
```

### Автозапуск при загрузке

Панель не прописывается в автозагрузку автоматически — это сознательно, чтобы ничего не сломать в прошивке. Если нужно, добавьте вызов `start.sh` в свой init-скрипт (`/etc/init.d`, `rc.local` или `install-recovery.sh` в зависимости от прошивки).

---

## Обновление

- Через интерфейс: баннер «Доступно обновление» → **Обновить**.
- Или повторно тем же `curl … | sh`.

---

## Удаление

```sh
killall alice-httpd 2>/dev/null || pkill alice-httpd
rm -rf /data/local/alice-panel      # Android
rm -rf /usr/local/alice-panel       # Buildroot
```

---

## Поддерживаемые устройства

| Устройство | Платформа | Статус |
|---|---|---|
| Яндекс Станция 1 (`tulip-d1`) | Android 6.0.1 | поддерживается |
| Яндекс Станция Миди (`cucumber-dvt2`) | Buildroot / Quasar | поддерживается |
| Другие aarch64-станции с root и Linux/Android | — | базово: панель запустится, профиль можно подставить свой |

Профиль железа лежит в `repo/profiles/`: `station-1.json` и `midi.json`. Как сделать свой — см. [docs/PROFILE.md](docs/PROFILE.md).

---

## Файлы на колонке

| Что | Где |
|---|---|
| Панель | `/data/local/alice-panel` (Android) · `/usr/local/alice-panel` (buildroot) |
| Конфиг профиля | `<панель>/repo/station-profile.json` |
| Лог | `<панель>/httpd.log` |
| Рестарт | `sh <панель>/start.sh` |

Порт по умолчанию — **8080**.

---

## Сборка из исходников

Нужны Go 1.21+ и Node 18+.

```bash
# бэкенд (бинарь под aarch64)
cd httpd && ./build.sh            # → dist/alice-httpd-linux-arm64

# фронтенд
cd web && npm i && npm run build  # → web/dist

# релизный архив для GitHub Release
bash scripts/pack-release.sh      # → alice-panel-station.tar
```

Проверка локально (macOS, без колонки):

```bash
./dist/alice-httpd-darwin-arm64 -listen 127.0.0.1:8080 -root web/dist
```

---

## Структура проекта

```
httpd/          Go-бэкенд панели: API, PTY, led_util, apkg
  main.go       API /api/system, профиль, цвета корпуса, обновления
  apkg.go       работа с apkg
  led.go        legacy-подсветка Станции 1
  build.sh      сборка бинарей
web/            React + Vite: панель (обзор, железо, подсветка, пакеты, терминал)
  public/station/  официальные рендеры колонки
repo/
  profiles/     профили железа: station-1.json, midi.json
  station-profile.json  профиль по умолчанию
wled/           WLED-эмулятор: Go + встроенный веб-интерфейс
  web/index.html  страница WLED и визуализация кольца
  build.sh        сборка wled-station
scripts/        pack-release.sh — сборка архива релиза
docs/           скриншоты и документация (INSTALL, PROFILE, WLED)
install.sh      установщик панели
install-wled.sh установщик WLED-эмулятора
```

---

## API (кратко)

| Метод | Что |
|---|---|
| `GET /api/health` | версия, модель, платформа |
| `GET /api/system` | профиль станции + живые метрики |
| `GET /api/packages` | каталог apkg и установленное |
| `POST /api/install/<name>` / `POST /api/remove/<name>` | установка / удаление пакета |
| `GET /api/display` / `GET /api/display/screenshot` | дисплей и снимок |
| `GET /api/update/check` / `POST /api/update` | проверка и установка обновления |
| `WS /ws/shell` | терминал |

WLED-эмулятор (`http://IP/`): `GET /json/info`, `GET|POST /json/state`, `/json/effects`,
`/json/palettes`, `/presets.json`, `/win`; UDP 21324, E1.31 5568, Art-Net 6454.

---

## Частые проблемы

**`curl: (60) SSL certificate problem`** — добавьте `-k`, на колонке нет CA-бандла.

**Панель не открывается** — проверьте, что процесс жив: `ps w | grep alice-httpd`, и смотрите `httpd.log`. Порт занят? Запустите с `PANEL_LISTEN=0.0.0.0:8081`.

**`killall: not found`** — на некоторых прошивках нет `killall`/`pkill`; используйте `kill <pid>` из `ps`.

**Пустые поля в «Обзоре»** — не подхватился профиль. Положите свой `repo/station-profile.json` (см. [docs/PROFILE.md](docs/PROFILE.md)).

**WLED-вкладка пустая** — WLED не отвечает на `:80`. Проверьте `curl http://IP/json/info`. Без WLED на Станции 1 доступен режим `led_util`.

---

## Благодарности

- **[initialfox](https://github.com/initialfox)** — оригинальный проект [yandex-station-1-panel](https://github.com/initialfox/yandex-station-1-panel) и репозиторий пакетов [yandex-station-repo](https://github.com/initialfox/yandex-station-repo), с которых всё началось.
- Сообществу 4PDA — за тему «Обход Яндекс.Станции» и тесты на живых устройствах.

## Лицензия

Оригинальный проект `initialfox/yandex-station-1-panel` не содержит файла лицензии, поэтому здесь она тоже не навязывается: используйте код на тех же условиях, что и оригинал, и сохраняйте ссылку на автора. Если вы автор и хотите задать лицензию — добавьте `LICENSE` в репозиторий.
